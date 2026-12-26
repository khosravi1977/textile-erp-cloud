package main

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"textile-operational-cycle/internal/supervisorgraph"
)

// supervisorYarnInDraft mirrors the fields the yarn-in form sends for pre-save
// guidance. The coach only reads this draft; it never forwards it to nakhVor
// and never inserts or updates a nakh_vor row.
type supervisorYarnInDraft struct {
	ID        int64   `json:"id"`
	EditingID int64   `json:"editing_id"`
	Hambaft   string  `json:"hambaft"`
	Weight    float64 `json:"weight"`
	MoshID    int64   `json:"mosh_id"`
	NakhID    int64   `json:"nakh_id"`
	Delete    bool    `json:"delete"`
}

// evaluateSupervisorYarnIn is read-only pre-save guidance for W-A01. It mirrors
// the checks in nakhVor(): a non-empty normalised hambaft, a finite positive
// weight, and an owner (mosh_name) and yarn type (nakh_name) that exist. A new
// inbound only raises the warehouse balance, so a valid draft is ALLOW with its
// before/after balance shown as step evidence.
//
// Editing (id or editing_id > 0) uses the same field rules and first checks
// that the nakh_vor row nakhVor() would UPDATE still exists: the handler
// switches to its UPDATE branch on id > 0 and answers 404 when no row matches.
// id is the target the handler reads; editing_id is the draft-only marker the
// form bridge may send, so it is only a fallback when id is absent. A missing
// row is GUIDE E-002 (NOT_FOUND). The handler's 409 guard is also mirrored: the
// edited row's old weight is removed from its old (mosh, hambaft, yarn) bucket
// and the new weight is added back only when the bucket key is unchanged
// (sameText, like the handler); a resulting balance below -0.001 is GUIDE
// A-003 (YARN_BALANCE_SHORTAGE) because outbound or salon records already
// consumed that inbound. Every read error becomes G-002 UNKNOWN. Only SELECTs
// run; nothing is written.
//
// When Delete is true the evaluator runs the read-only delete preflight in
// evaluateSupervisorYarnInDelete instead: only the target id (id, or editing_id
// as the form-bridge fallback) matters, and the create/update field checks do
// not apply.
func (a *app) evaluateSupervisorYarnIn(graph *supervisorgraph.Graph, draft supervisorYarnInDraft) supervisorEvaluation {
	if draft.Delete {
		return a.evaluateSupervisorYarnInDelete(graph, draft)
	}
	// nakhVor() switches to its UPDATE branch on id > 0 and reads only `id`
	// from the POST body; editing_id is the draft-only marker the form bridge
	// sends. Prefer id (the handler's choice) and fall back to editing_id so
	// both draft shapes an evaluate caller can send resolve the same target.
	editID := draft.ID
	if editID <= 0 {
		editID = draft.EditingID
	}
	operation := "yarn_in.create"
	if editID > 0 {
		operation = "yarn_in.update"
	}
	evaluation, _ := newSupervisorCoachEvaluation(graph, "nakh-vor", operation)

	var oldWeight float64
	var oldHambaft, oldMosh, oldNakh string
	if editID > 0 {
		// The handler's UPDATE ... WHERE id_nakh_vor=? affects no row for a
		// missing id and answers 404. This SELECT checks the same condition
		// and reads the old values its balance guard uses, without changing
		// the record.
		err := a.queryRow(`SELECT COALESCE(w_vor_nakh_vor,0),COALESCE(hambaft_nakh_vor,''),COALESCE(moshname_nakh_vor,''),COALESCE(nakh_name_nakh_vor,'') FROM nakh_vor WHERE id_nakh_vor=?`, editID).Scan(&oldWeight, &oldHambaft, &oldMosh, &oldNakh)
		switch {
		case err == nil:
		case errors.Is(err, sql.ErrNoRows):
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "E-002", Decision: "GUIDE", ReasonCode: "NOT_FOUND",
				Message:    fmt.Sprintf("رکورد ورود نخ در حال ویرایش با شناسهٔ %d پیدا نشد؛ احتمالاً قبلاً حذف شده است. صفحه را تازه‌سازی کن و رکورد موجود را دوباره برای ویرایش انتخاب کن.", editID),
				Numbers:    map[string]float64{"edit_id": float64(editID)},
				NextAction: &supervisorNext{Tab: "nakh-vor", Label: "تازه‌سازی فهرست ورود نخ", Field: "id"},
			})
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		default:
			addSupervisorUnknown(&evaluation, "خواندن رکورد ورود نخ در حال ویرایش انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
	}

	hambaft := strings.TrimSpace(machineDigits(strings.TrimSpace(draft.Hambaft)))
	weightFinite := finiteSalonNumber(draft.Weight)
	missing := make([]string, 0, 4)
	invalid := make([]string, 0, 1)
	if hambaft == "" {
		missing = append(missing, "هم‌بافت نخ")
	}
	if draft.Weight == 0 {
		missing = append(missing, "وزن")
	}
	if !weightFinite || draft.Weight < 0 {
		invalid = append(invalid, "وزن (باید عددی متناهی و بیشتر از صفر باشد)")
	}
	if draft.MoshID <= 0 {
		missing = append(missing, "مشتری")
	}
	if draft.NakhID <= 0 {
		missing = append(missing, "نوع نخ")
	}
	if len(missing) > 0 || len(invalid) > 0 {
		reasonCode := "DRAFT_INCOMPLETE"
		parts := make([]string, 0, 2)
		if len(missing) > 0 {
			parts = append(parts, "این موارد را کامل کن: "+supervisorMissingList(missing))
		}
		if len(invalid) > 0 {
			reasonCode = "INVALID_WEIGHT"
			parts = append(parts, "این مقدار معتبر نیست: "+supervisorMissingList(invalid))
		}
		finding := supervisorSalonNumber{
			RuleID: "A-001", Decision: "GUIDE", ReasonCode: reasonCode,
			Message:    "برای بررسی ورود نخ " + strings.Join(parts, "؛ ") + ".",
			NextAction: &supervisorNext{Tab: "nakh-vor", Label: "تکمیل فرم ورود نخ", Field: "form"},
		}
		if reasonCode == "INVALID_WEIGHT" {
			if len(missing) == 0 {
				finding.NextAction = &supervisorNext{Tab: "nakh-vor", Label: "اصلاح وزن ورود نخ", Field: "weight"}
			}
			if weightFinite {
				// A non-finite weight is not representable in the JSON response,
				// so only a finite (negative) value is echoed as a number.
				finding.Numbers = map[string]float64{"weight": draft.Weight}
			}
		}
		addSupervisorFinding(&evaluation, finding)
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	draftEvidence := fmt.Sprintf("fields=complete hambaft=%s weight=%.3f mosh_id=%d nakh_id=%d",
		hambaft, draft.Weight, draft.MoshID, draft.NakhID)
	if editID > 0 {
		draftEvidence = fmt.Sprintf("edit_id=%d exists=true old_weight=%.3f old_hambaft=%s old_mosh=%s old_nakh=%s ",
			editID, oldWeight, oldHambaft, oldMosh, oldNakh) + draftEvidence
	}
	setSupervisorStep(&evaluation, "draft_fields", "done", draftEvidence)

	moshName, moshErr := a.nameByID("mosh_name", "id_mosh_name", "name_mosh", draft.MoshID)
	nakhName, nakhErr := a.nameByID("nakh_name", "id_nakh_name", "name_nakh_name", draft.NakhID)
	if (moshErr != nil && !errors.Is(moshErr, sql.ErrNoRows)) ||
		(nakhErr != nil && !errors.Is(nakhErr, sql.ErrNoRows)) {
		addSupervisorUnknown(&evaluation, "خواندن مشتری یا نوع نخ انتخاب‌شده انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	moshMissing := errors.Is(moshErr, sql.ErrNoRows)
	nakhMissing := errors.Is(nakhErr, sql.ErrNoRows)
	if moshMissing || nakhMissing {
		reasonCode := "INVALID_OWNER_OR_YARN"
		message := fmt.Sprintf("مشتری انتخاب‌شده با شناسهٔ %d و نوع نخ انتخاب‌شده با شناسهٔ %d در اطلاعات اولیه پیدا نشدند؛ آن‌ها را از فهرست‌های معتبر انتخاب کن.", draft.MoshID, draft.NakhID)
		next := &supervisorNext{Tab: "nakh-vor", Label: "انتخاب مشتری و نوع نخ از اطلاعات اولیه", Field: "owner_yarn"}
		switch {
		case moshMissing && !nakhMissing:
			reasonCode = "INVALID_OWNER"
			message = fmt.Sprintf("مشتری انتخاب‌شده با شناسهٔ %d در اطلاعات اولیه پیدا نشد؛ آن را از فهرست معتبر انتخاب کن.", draft.MoshID)
			next = &supervisorNext{Tab: "nakh-vor", Label: "انتخاب مجدد مشتری", Field: "mosh_id"}
		case nakhMissing && !moshMissing:
			reasonCode = "INVALID_YARN"
			message = fmt.Sprintf("نوع نخ انتخاب‌شده با شناسهٔ %d در اطلاعات اولیه پیدا نشد؛ آن را از فهرست معتبر انتخاب کن.", draft.NakhID)
			next = &supervisorNext{Tab: "nakh-vor", Label: "انتخاب مجدد نوع نخ", Field: "nakh_id"}
		}
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "A-001", Decision: "GUIDE", ReasonCode: reasonCode,
			Message: message,
			Numbers: map[string]float64{
				"mosh_id": float64(draft.MoshID), "nakh_id": float64(draft.NakhID),
			},
			NextAction: next,
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	ownerYarnEvidence := fmt.Sprintf("mosh_id=%d owner=%s nakh_id=%d yarn=%s hambaft=%s",
		draft.MoshID, moshName, draft.NakhID, nakhName, hambaft)
	sameKey := false
	if editID > 0 {
		// nakhVor() decides whether the edited row stays in the same balance
		// bucket with sameText (trim + case-insensitive); the bucket itself is
		// still read with the old row's literal stored values.
		sameKey = sameText(oldHambaft, hambaft) && sameText(oldMosh, moshName) && sameText(oldNakh, nakhName)
		ownerYarnEvidence += fmt.Sprintf(" same_key=%t", sameKey)
	}
	setSupervisorStep(&evaluation, "owner_yarn", "done", ownerYarnEvidence)

	if editID > 0 {
		oldBalance, oldInbound, oldOutbound, oldSalonNet, err := a.supervisorYarnInWarehouseBalance(oldMosh, oldHambaft, oldNakh)
		if err != nil {
			addSupervisorUnknown(&evaluation, "خواندن موجودی انبار این نخ انجام نشد؛ اثر ویرایش بر موازنه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
		// This is the exact guard nakhVor() runs before its UPDATE: take the
		// edited row's old weight out of its old bucket and put the new weight
		// back only when the bucket key is unchanged.
		remaining := oldBalance - oldWeight
		if sameKey {
			remaining += draft.Weight
		}
		if remaining < -0.001 {
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "A-003", Decision: "GUIDE", ReasonCode: "YARN_BALANCE_SHORTAGE",
				Message: fmt.Sprintf("این ورود نخ را نمی‌توان به این شکل ویرایش کرد: موجودی انبار همین نخ پس از ویرایش %.3f کیلوگرم منفی می‌شود. بخشی از این ورود در خروجی یا ورود سالن مصرف شده است؛ ابتدا گردش‌های مرتبط را اصلاح کن یا وزن/کلید را طوری تغییر بده که موازنه منفی نشود.", remaining),
				Numbers: map[string]float64{
					"edit_id": float64(editID), "stock_before": oldBalance,
					"old_weight": oldWeight, "weight": draft.Weight, "balance_after": remaining,
					"inbound": oldInbound, "outbound": oldOutbound, "salon_net": oldSalonNet,
				},
				NextAction: &supervisorNext{Tab: "nakh-vor", Label: "بازبینی گردش‌های مرتبط یا اصلاح وزن ورود نخ", Field: "weight"},
			})
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
		if sameKey {
			setSupervisorStep(&evaluation, "stock_effect", "done",
				fmt.Sprintf("edit_id=%d same_key=true stock_before=%.3f stock_after=%.3f delta=%+.3f old_weight=%.3f weight=%.3f inbound=%.3f outbound=%.3f salon_net=%.3f",
					editID, oldBalance, remaining, draft.Weight-oldWeight, oldWeight, draft.Weight, oldInbound, oldOutbound, oldSalonNet))
		} else {
			newBalance, newInbound, newOutbound, newSalonNet, err := a.supervisorYarnInWarehouseBalance(moshName, hambaft, nakhName)
			if err != nil {
				addSupervisorUnknown(&evaluation, "خواندن موجودی انبار نخ انتخاب‌شده انجام نشد؛ اثر ویرایش بر موازنه نامعلوم است.")
				finishSupervisorEvaluation(&evaluation)
				return evaluation
			}
			setSupervisorStep(&evaluation, "stock_effect", "done",
				fmt.Sprintf("edit_id=%d same_key=false old_stock_before=%.3f old_stock_after=%.3f old_delta=%+.3f new_stock_before=%.3f new_stock_after=%.3f new_delta=%+.3f old_weight=%.3f weight=%.3f old_inbound=%.3f old_outbound=%.3f old_salon_net=%.3f new_inbound=%.3f new_outbound=%.3f new_salon_net=%.3f",
					editID, oldBalance, oldBalance-oldWeight, -oldWeight, newBalance, newBalance+draft.Weight, draft.Weight,
					oldWeight, draft.Weight, oldInbound, oldOutbound, oldSalonNet, newInbound, newOutbound, newSalonNet))
		}
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	balanceBefore, inbound, outbound, salonNet, err := a.supervisorYarnInWarehouseBalance(moshName, hambaft, nakhName)
	if err != nil {
		addSupervisorUnknown(&evaluation, "خواندن موجودی انبار این نخ انجام نشد؛ اثر ورود بر موازنه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	balanceAfter := balanceBefore + draft.Weight
	setSupervisorStep(&evaluation, "stock_effect", "done",
		fmt.Sprintf("stock_before=%.3f stock_after=%.3f delta=+%.3f weight=%.3f inbound=%.3f outbound=%.3f salon_net=%.3f",
			balanceBefore, balanceAfter, draft.Weight, draft.Weight, inbound, outbound, salonNet))
	finishSupervisorEvaluation(&evaluation)
	return evaluation
}

// supervisorYarnInWarehouseBalance repeats the aggregate warehouse balance
// (owner + hambaft + yarn) that warehouseYarnBalance computes, but surfaces
// read errors so the coach can return G-002 instead of treating a failed read
// as zero. It only SELECTs.
func (a *app) supervisorYarnInWarehouseBalance(owner, hambaft, yarn string) (balance, inbound, outbound, salonNet float64, err error) {
	err = a.queryRow(`SELECT
		(SELECT COALESCE(SUM(w_vor_nakh_vor),0) FROM nakh_vor WHERE moshname_nakh_vor=? AND hambaft_nakh_vor=? AND nakh_name_nakh_vor=?),
		(SELECT COALESCE(SUM(ABS(w_vor_nakh_khor)),0) FROM nakh_khor WHERE COALESCE(NULLIF(owner_mosh_nakh_khor,''),moshname_nakh_khor)=? AND hambaft_nakh_khor=? AND nakh_name_nakh_khor=? AND id_nakh_khor<>0),
		(SELECT COALESCE(SUM(w_nakh_salon),0) FROM nakh_salon WHERE mosh_name_nakh_salon=? AND ham_nakh_salon=? AND COALESCE(nakh_name_nakh_salon,'')=? AND id_nakh_salon<>0)`,
		owner, hambaft, yarn, owner, hambaft, yarn, owner, hambaft, yarn).Scan(&inbound, &outbound, &salonNet)
	if err != nil {
		return 0, 0, 0, 0, err
	}
	return inbound - outbound - salonNet, inbound, outbound, salonNet, nil
}

// evaluateSupervisorYarnInDelete is the read-only delete preflight for the
// yarn-in form (W-A01). nakhVorByID() reads the target row's old weight and
// (owner, hambaft, yarn) key, then refuses the DELETE with 409 when removing
// that weight would leave the warehouse balance of the same bucket below
// -0.001, because outbound or salon records have already consumed that inbound.
// The handler has no other existence or dependency guard: a missing row is
// simply deleted with zero affected rows and a read error is ignored. The coach
// still reports a missing target as GUIDE E-002 (NOT_FOUND) and any read error
// as UNKNOWN G-002 so a delete is never presented as a safe candidate without
// facts. This function only runs SELECTs: it never calls nakhVorByID() or any
// DELETE/UPDATE/INSERT, and the final delete stays the user's confirmed action
// checked again by the handler.
func (a *app) evaluateSupervisorYarnInDelete(graph *supervisorgraph.Graph, draft supervisorYarnInDraft) supervisorEvaluation {
	// nakhVorByID() takes the target only from the URL id; the draft's id is
	// its direct counterpart and editing_id is the form-bridge fallback. Prefer
	// id, like the update branch, and fall back to editing_id only when absent.
	targetID := draft.ID
	if targetID <= 0 {
		targetID = draft.EditingID
	}
	evaluation, _ := newSupervisorCoachEvaluation(graph, "nakh-vor", "yarn_in.delete")
	if targetID <= 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "NOT_FOUND",
			Message:    "شناسهٔ رکورد ورود نخ برای حذف مشخص نیست؛ رکورد موجود را از فهرست ورود نخ انتخاب کن و دوباره تلاش کن.",
			NextAction: &supervisorNext{Tab: "nakh-vor", Label: "انتخاب رکورد ورود نخ برای حذف", Field: "id"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	var oldWeight float64
	var oldHambaft, oldMosh, oldNakh string
	err := a.queryRow(`SELECT COALESCE(w_vor_nakh_vor,0),COALESCE(hambaft_nakh_vor,''),COALESCE(moshname_nakh_vor,''),COALESCE(nakh_name_nakh_vor,'') FROM nakh_vor WHERE id_nakh_vor=?`, targetID).
		Scan(&oldWeight, &oldHambaft, &oldMosh, &oldNakh)
	switch {
	case err == nil:
	case errors.Is(err, sql.ErrNoRows):
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "NOT_FOUND",
			Message:    fmt.Sprintf("رکورد ورود نخ در حال حذف با شناسهٔ %d پیدا نشد؛ احتمالاً قبلاً حذف شده است. صفحه را تازه‌سازی کن و رکورد موجود را دوباره برای حذف انتخاب کن.", targetID),
			Numbers:    map[string]float64{"edit_id": float64(targetID)},
			NextAction: &supervisorNext{Tab: "nakh-vor", Label: "تازه‌سازی فهرست ورود نخ", Field: "id"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	default:
		addSupervisorUnknown(&evaluation, "خواندن رکورد ورود نخ در حال حذف انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	setSupervisorStep(&evaluation, "draft_fields", "done",
		fmt.Sprintf("delete=true edit_id=%d exists=true handler=nakhVorByID old_weight=%.3f old_hambaft=%s old_mosh=%s old_nakh=%s",
			targetID, oldWeight, oldHambaft, oldMosh, oldNakh))
	setSupervisorStep(&evaluation, "owner_yarn", "done",
		fmt.Sprintf("delete=true hambaft=%s owner=%s yarn=%s", oldHambaft, oldMosh, oldNakh))

	balanceBefore, inbound, outbound, salonNet, err := a.supervisorYarnInWarehouseBalance(oldMosh, oldHambaft, oldNakh)
	if err != nil {
		addSupervisorUnknown(&evaluation, "خواندن موجودی انبار این نخ برای بررسی حذف انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	// This is the exact guard nakhVorByID() runs before its DELETE: take the
	// deleted row's weight out of its own bucket and compare with -0.001.
	remaining := balanceBefore - oldWeight
	if remaining < -0.001 {
		setSupervisorStep(&evaluation, "stock_effect", "remaining",
			fmt.Sprintf("delete=true edit_id=%d stock_before=%.3f old_weight=%.3f stock_after=%.3f delta=%+.3f balance_after=%.3f inbound=%.3f outbound=%.3f salon_net=%.3f blocked=true handler=nakhVorByID",
				targetID, balanceBefore, oldWeight, remaining, -oldWeight, remaining, inbound, outbound, salonNet))
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "A-003", Decision: "GUIDE", ReasonCode: "YARN_BALANCE_SHORTAGE",
			Message: fmt.Sprintf("این ورود نخ را نمی‌توان حذف کرد: موجودی انبار همین نخ پس از حذف %.3f کیلوگرم منفی می‌شود. بخشی از این ورود در خروجی یا ورود سالن مصرف شده است؛ ابتدا گردش‌های مرتبط را اصلاح کن یا رکورد دیگری را برای حذف انتخاب کن.", remaining),
			Numbers: map[string]float64{
				"edit_id": float64(targetID), "id": float64(targetID), "stock_before": balanceBefore,
				"old_weight": oldWeight, "weight": oldWeight, "balance_after": remaining,
				"inbound": inbound, "outbound": outbound, "salon_net": salonNet,
			},
			NextAction: &supervisorNext{Tab: "nakh-vor", Label: "بازبینی گردش‌های مرتبط پیش از حذف ورود نخ", Field: "id"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	setSupervisorStep(&evaluation, "stock_effect", "done",
		fmt.Sprintf("delete=true edit_id=%d stock_before=%.3f old_weight=%.3f stock_after=%.3f delta=%+.3f balance_after=%.3f inbound=%.3f outbound=%.3f salon_net=%.3f handler_balance_guard=-0.001",
			targetID, balanceBefore, oldWeight, remaining, -oldWeight, remaining, inbound, outbound, salonNet))
	finishSupervisorEvaluation(&evaluation)
	setSupervisorStep(&evaluation, "ready", "current",
		fmt.Sprintf("delete=true edit_id=%d final_delete=user_confirmed handler_final_check=nakhVorByID awaits_handler=true; coach_deleted=false", targetID))
	evaluation.Summary = fmt.Sprintf("پیش‌بررسی حذف ورود نخ شمارهٔ %d: رکورد در nakh_vor وجود دارد و وزن ثبت‌شدهٔ آن %.3f کیلوگرم است. اگر حذف شود موجودی انبار همین نخ از %.3f به %.3f کیلوگرم می‌رسد (ورودی %.3f، خروجی %.3f، ورود سالن %.3f). handler ورود نخ (nakhVorByID) پیش از حذف همین موازنه را با آستانهٔ -0.001 بررسی می‌کند و تا وقتی نتیجه منفی نشود جلوی حذف را نمی‌گیرد. حذف نهایی فقط با تأیید خود کاربر و بررسی نهایی همان handler انجام می‌شود؛ جوجو فقط می‌خواند و چیزی حذف نمی‌کند.", targetID, oldWeight, balanceBefore, remaining, inbound, outbound, salonNet)
	return evaluation
}
