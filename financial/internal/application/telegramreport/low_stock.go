package telegramreport

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/lib/pq"
)

const (
	// lowStockThreshold is the piece count that starts a restock report. The
	// operational screen stores whole pieces, so 0 and 1 mean "order more".
	lowStockThreshold = 2
	// lowStockInterval is how often the spare-parts inventories are inspected.
	lowStockInterval = 5 * time.Minute
	// lowStockReminder re-sends the list while parts stay below the threshold
	// so a restock that was forgotten does not disappear from the manager's
	// chat after the first alert.
	lowStockReminder = 24 * time.Hour
)

// lowStockItem is one spare part below the threshold with the number and stock
// the manager needs to order it.
type lowStockItem struct {
	ID       int64
	Name     string
	Number   string
	Quantity int64
}

// lowStockState is what the last report said about a part, used to detect a
// new shortage and to keep the daily reminder cadence.
type lowStockState struct {
	Quantity  int64
	AlertedAt time.Time
}

// lowStockRecipient is one manager chat that should receive the restock report.
type lowStockRecipient struct {
	id     int64
	chatID string
}

// lowStockTarget is one company that has alert recipients, together with the
// operational schema that holds its spare-parts inventory.
type lowStockTarget struct {
	companyID   int64
	companyName string
	schema      string
	timezone    string
	recipients  []lowStockRecipient
}

// lowStockLoop reports spare parts that need supplying. It lives in the
// telegram service because that service already owns the Telegram and Rubika
// credentials and the manager's chat recipients.
func (s *Service) lowStockLoop(ctx context.Context) {
	ticker := time.NewTicker(lowStockInterval)
	defer ticker.Stop()
	s.checkLowStock(ctx)
	for {
		select {
		case <-ticker.C:
			s.checkLowStock(ctx)
		case <-ctx.Done():
			return
		}
	}
}

// checkLowStock inspects every company with alert recipients and sends one
// consolidated restock report when a part crosses the threshold, when stock
// drops further, or when a still-low part has not been reported for a day.
func (s *Service) checkLowStock(ctx context.Context) {
	targets, err := s.lowStockTargets(ctx)
	if err != nil {
		log.Printf("low stock alert query error: %v", err)
		return
	}
	now := time.Now()
	for _, target := range targets {
		items, err := s.lowStockItems(ctx, target.schema)
		if err != nil {
			// Older tenant schemas may predate the spare-parts inventory.
			log.Printf("low stock read %s: %v", target.schema, err)
			continue
		}
		previous, err := s.lowStockState(ctx, target.companyID)
		if err != nil {
			log.Printf("low stock state read %d: %v", target.companyID, err)
			continue
		}
		alert := lowStockNeedsAlert(items, previous, now)
		reported := false
		if alert {
			local := now
			if location, err := time.LoadLocation(strings.TrimSpace(target.timezone)); err == nil {
				local = now.In(location)
			}
			text := formatLowStockAlert(target.companyName, items, local)
			for _, recipient := range target.recipients {
				if recipient.chatID == "" {
					continue
				}
				if _, err := s.sendMessage(ctx, recipient.chatID, text); err != nil {
					log.Printf("low stock telegram send failed: %v", err)
					continue
				}
				reported = true
			}
			for _, recipient := range target.recipients {
				if ok, err := s.mirrorRubika(ctx, target.companyID, recipient.id, text); err != nil {
					log.Printf("low stock rubika send failed: %v", err)
				} else if ok {
					reported = true
				}
			}
		}
		if alert && !reported {
			// Nothing reached the manager, so keep the previous state and let
			// the next cycle retry instead of waiting for the daily reminder.
			continue
		}
		if err := s.saveLowStockState(ctx, target.companyID, items, previous, now, alert); err != nil {
			log.Printf("low stock state save %d: %v", target.companyID, err)
		}
	}
}

// lowStockTargets groups the alert recipients per company and resolves the
// operational schema that stores that company's parts.
func (s *Service) lowStockTargets(ctx context.Context) ([]lowStockTarget, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT r.company_id, r.id, r.chat_id, COALESCE(c.timezone,'')
		FROM telegram_report_recipients r
		JOIN telegram_report_configs c ON c.company_id=r.company_id
		WHERE r.enabled=TRUE AND r.receive_alerts=TRUE
		  AND (r.chat_id<>'' OR COALESCE(r.rubika_chat_id,'')<>'')
		ORDER BY r.company_id, r.id
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	targets := []lowStockTarget{}
	index := map[int64]int{}
	for rows.Next() {
		var companyID int64
		var recipientID int64
		var chatID, timezone string
		if err := rows.Scan(&companyID, &recipientID, &chatID, &timezone); err != nil {
			return nil, err
		}
		position, ok := index[companyID]
		if !ok {
			position = len(targets)
			index[companyID] = position
			targets = append(targets, lowStockTarget{companyID: companyID, timezone: timezone})
		}
		targets[position].recipients = append(targets[position].recipients,
			lowStockRecipient{id: recipientID, chatID: chatID})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	resolved := targets[:0]
	for _, target := range targets {
		var companyName, schemaName string
		err := s.db.QueryRowContext(ctx, `
			SELECT COALESCE(company_name,''), schema_name
			FROM public.operational_tenants
			WHERE external_company_id=$1 AND active=1
			ORDER BY id DESC
			LIMIT 1
		`, target.companyID).Scan(&companyName, &schemaName)
		if err != nil {
			// A company without an operational tenant has no spare parts.
			continue
		}
		target.companyName = companyName
		target.schema = schemaName
		resolved = append(resolved, target)
	}
	return resolved, nil
}

// lowStockItems lists the parts of one tenant schema below the threshold.
func (s *Service) lowStockItems(ctx context.Context, schema string) ([]lowStockItem, error) {
	query := fmt.Sprintf(`
		SELECT id_spare_inventory, COALESCE(part_name,''), COALESCE(part_number,''), COALESCE(quantity,0)
		FROM %s.spare_parts_inventory
		WHERE COALESCE(quantity,0) < $1
		ORDER BY COALESCE(quantity,0), COALESCE(part_name,'')
	`, pq.QuoteIdentifier(strings.TrimSpace(schema)))
	rows, err := s.db.QueryContext(ctx, query, lowStockThreshold)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []lowStockItem{}
	for rows.Next() {
		var item lowStockItem
		if err := rows.Scan(&item.ID, &item.Name, &item.Number, &item.Quantity); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// lowStockState loads what the last report stored for a company.
func (s *Service) lowStockState(ctx context.Context, companyID int64) (map[int64]lowStockState, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT part_id, quantity, alerted_at
		FROM operational_low_stock_alerts
		WHERE company_id=$1
	`, companyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	state := map[int64]lowStockState{}
	for rows.Next() {
		var partID int64
		var item lowStockState
		if err := rows.Scan(&partID, &item.Quantity, &item.AlertedAt); err != nil {
			return nil, err
		}
		state[partID] = item
	}
	return state, rows.Err()
}

// saveLowStockState stores the current shortage list. Only a report refreshes
// the alert time, so an unchanged shortage still triggers the daily reminder.
func (s *Service) saveLowStockState(
	ctx context.Context,
	companyID int64,
	items []lowStockItem,
	previous map[int64]lowStockState,
	now time.Time,
	reported bool,
) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	keep := make([]int64, 0, len(items))
	for _, item := range items {
		alertedAt := now
		if !reported {
			if prev, ok := previous[item.ID]; ok {
				alertedAt = prev.AlertedAt
			}
		}
		keep = append(keep, item.ID)
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO operational_low_stock_alerts(company_id,part_id,quantity,part_name,part_number,alerted_at)
			VALUES($1,$2,$3,$4,$5,$6)
			ON CONFLICT(company_id,part_id) DO UPDATE SET
				quantity=EXCLUDED.quantity,
				part_name=EXCLUDED.part_name,
				part_number=EXCLUDED.part_number,
				alerted_at=EXCLUDED.alerted_at
		`, companyID, item.ID, item.Quantity, item.Name, item.Number, alertedAt); err != nil {
			return err
		}
	}
	if len(keep) == 0 {
		_, err = tx.ExecContext(ctx, `DELETE FROM operational_low_stock_alerts WHERE company_id=$1`, companyID)
	} else {
		_, err = tx.ExecContext(ctx, `DELETE FROM operational_low_stock_alerts WHERE company_id=$1 AND NOT (part_id = ANY($2))`, companyID, pq.Array(keep))
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

// lowStockNeedsAlert reports whether the manager must be told now: a part just
// fell below the threshold, its stock dropped further, or a part that is still
// low has not been reported for a day.
func lowStockNeedsAlert(items []lowStockItem, previous map[int64]lowStockState, now time.Time) bool {
	for _, item := range items {
		prev, ok := previous[item.ID]
		if !ok || item.Quantity < prev.Quantity {
			return true
		}
		if prev.AlertedAt.IsZero() || now.Sub(prev.AlertedAt) >= lowStockReminder {
			return true
		}
	}
	return false
}

// formatLowStockAlert renders the restock report sent to Telegram and Rubika.
func formatLowStockAlert(company string, items []lowStockItem, now time.Time) string {
	var report strings.Builder
	report.WriteString("⚠️ هشدار تأمین قطعات — Textile ERP\n")
	report.WriteString("🏢 شرکت: " + fallback(strings.TrimSpace(company), "-") + "\n")
	report.WriteString("🗓 " + now.Format("2006-01-02 15:04") + "\n\n")
	report.WriteString("قطعات زیر به حد بحرانی رسیده‌اند (موجودی کمتر از ۲ عدد):\n")
	for _, item := range items {
		number := strings.TrimSpace(item.Number)
		if number == "" {
			number = "-"
		}
		report.WriteString(fmt.Sprintf("• %s | شماره: %s | موجودی: %s\n",
			fallback(strings.TrimSpace(item.Name), "بدون نام"),
			number,
			formatNumber(float64(item.Quantity)),
		))
	}
	report.WriteString("\nلطفاً برای تأمین این قطعات اقدام کنید.")
	return report.String()
}
