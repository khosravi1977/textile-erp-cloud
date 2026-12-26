package main

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"textile-operational-cycle/internal/supervisorgraph"
)

// supervisorUserDraft mirrors the fields the Users form sends for pre-save
// guidance on the "users" surface (W-S05). It deliberately carries no password
// value: the only password-related field is the boolean password_present,
// which tells the coach whether the form would submit one. JoJo never
// receives, reads, logs or returns a password and does not evaluate one. The
// regular users() POST remains the only place that accepts and hashes a
// password.
type supervisorUserDraft struct {
	ID              int64  `json:"id"`
	EditingID       int64  `json:"editing_id"`
	Username        string `json:"username"`
	Role            string `json:"role"`
	PasswordPresent bool   `json:"password_present"`
	// Delete selects the read-only pre-delete preflight instead of the
	// create-user guidance. In that mode the target is ID (or EditingID when
	// ID is absent); username and role are ignored, because the users DELETE
	// handler reads only the id in the URL.
	Delete bool `json:"delete"`
}

// supervisorUserRoles are the four options of the UsersManager role select
// (web/src/App.jsx) and the keys of its roleName() map. The order is also the
// order shown in the role guidance message.
var supervisorUserRoles = []string{"admin", "manager", "operator", "viewer"}

// supervisorUserRoleValid reports whether role is one of the UsersManager
// values. Comparison is exact: the handler stores the submitted string as-is
// and only "admin" (lower case) receives admin access. A blank role is filled
// with the handler default "viewer" before this check runs.
func supervisorUserRoleValid(role string) bool {
	for _, allowed := range supervisorUserRoles {
		if role == allowed {
			return true
		}
	}
	return false
}

// evaluateSupervisorUser is read-only pre-save guidance for W-S05 (creating a
// new user). It mirrors the checks the UsersManager form relies on:
//
//   - username must not be empty or whitespace-only. The handler stores the
//     raw string and login looks the user up by the trimmed value, so leading
//     or trailing spaces are guided away as well;
//   - a password must be present for a create: the handler rejects an empty
//     password, so password_present=false is GUIDE E-002 PASSWORD_REQUIRED.
//     Only the boolean presence flag is accepted; the password value itself
//     is never part of the draft;
//   - role must be one of the four UsersManager options. A blank role uses the
//     handler's default "viewer" (not the old form default "operator");
//   - username must be unique. The handler stores usernames exactly as typed
//     and users.username is a case-sensitive UNIQUE column in both SQLite and
//     Postgres, so uniqueness is an exact match: "Ali" and "ali" are distinct
//     accounts. Inactive users still occupy their username;
//   - an admin role is valid. It stays ALLOW; the role step and summary only
//     add a caution that this role grants full access.
//
// An existing username is a GUIDE because the user can still choose another
// name. Editing (id or editing_id > 0) is UNKNOWN because the live draft
// cannot be checked safely against the row it would replace. Every read error
// becomes G-002 UNKNOWN. The evaluator only SELECTs from users; it never
// creates, toggles, deletes or otherwise changes a user, menu access or
// session. Steps are marked done only after their facts were verified.
func (a *app) evaluateSupervisorUser(graph *supervisorgraph.Graph, draft supervisorUserDraft) supervisorEvaluation {
	if draft.Delete {
		return a.evaluateSupervisorUserDelete(graph, draft)
	}
	evaluation, _ := newSupervisorCoachEvaluation(graph, "users", "user.create")
	if draft.ID > 0 || draft.EditingID > 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "PILOT-EDIT-001", Decision: "UNKNOWN", ReasonCode: "EDIT_NOT_SUPPORTED",
			Message: "راهنمای زنده فعلاً فقط برای ثبت کاربر جدید است؛ برای ویرایش از اعتبارسنجی خود فرم و سرور استفاده کن.",
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	// users() stores the submitted username without trimming while login()
	// trims it before lookup, so surrounding whitespace would make the new
	// account impossible to sign in with. Guide it away instead of accepting.
	username := strings.TrimSpace(draft.Username)
	role := draft.Role
	roleDefaulted := role == ""
	if roleDefaulted {
		role = "viewer"
	}

	if username == "" {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "DRAFT_INCOMPLETE",
			Message:    "برای بررسی ساخت کاربر جدید نام کاربری را وارد کن.",
			NextAction: &supervisorNext{Tab: "users", Label: "ورود نام کاربری", Field: "username"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	if username != draft.Username {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "USERNAME_HAS_SURROUNDING_SPACES",
			Message:    "نام کاربری فاصلهٔ اضافه در ابتدا یا انتها دارد؛ فاصله‌ها را حذف کن تا هنگام ورود همان نام شناسایی شود.",
			NextAction: &supervisorNext{Tab: "users", Label: "اصلاح نام کاربری", Field: "username"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	if !draft.PasswordPresent {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "PASSWORD_REQUIRED",
			Message:    "برای ساخت کاربر جدید رمز عبور را در فرم وارد کن؛ سرور بدون رمز عبور کاربر را نمی‌سازد. فقط وجود رمز بررسی می‌شود و مقدار آن هرگز به راهنما فرستاده نمی‌شود.",
			NextAction: &supervisorNext{Tab: "users", Label: "ورود رمز عبور", Field: "password"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	fieldEvidence := fmt.Sprintf("fields=complete username=%s role=%s password_present=true", username, role)
	if roleDefaulted {
		fieldEvidence += " role_default=true"
	}
	setSupervisorStep(&evaluation, "draft_fields", "done", fieldEvidence)

	if !supervisorUserRoleValid(role) {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "INVALID_ROLE",
			Message:    "نقش کاربر معتبر نیست؛ یکی از نقش‌های مدیر سیستم، مدیر، اپراتور یا مشاهده‌گر را انتخاب کن.",
			NextAction: &supervisorNext{Tab: "users", Label: "اصلاح نقش کاربر", Field: "role"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	roleEvidence := fmt.Sprintf("role=%s allowed=true allowed_roles=%s", role, strings.Join(supervisorUserRoles, ","))
	if role == "admin" {
		roleEvidence += " full_access=true review_required=true"
	}
	setSupervisorStep(&evaluation, "role", "done", roleEvidence)

	// users() relies on the UNIQUE constraint of users.username, which is
	// case-sensitive and does not exclude inactive users. COUNT(*) mirrors
	// that exact-match rule; it never inspects or uses password_hash.
	var existing int64
	if err := a.queryRow(`SELECT COUNT(*) FROM users WHERE username=?`, username).Scan(&existing); err != nil {
		addSupervisorUnknown(&evaluation, "خواندن نام کاربری‌های موجود انجام نشد؛ یکتا بودن نام کاربری نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	if existing > 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "DUPLICATE_USERNAME",
			Message:    fmt.Sprintf("نام کاربری «%s» قبلاً ثبت شده است؛ برای ساخت کاربر جدید یک نام کاربری دیگر انتخاب کن.", username),
			NextAction: &supervisorNext{Tab: "users", Label: "اصلاح نام کاربری", Field: "username"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	// Account safety is the fact proven here: the name is free and the role is
	// one the form knows. Menu access is configured after creation in the same
	// UsersManager panel and is not part of this read-only draft.
	setSupervisorStep(&evaluation, "access", "done",
		fmt.Sprintf("username=%s username_unique=true role=%s", username, role))
	finishSupervisorEvaluation(&evaluation)

	// An admin account grants full access. It is a valid role, so it stays
	// ALLOW, but the summary carries a read-only caution without inventing a
	// WARN finding for a rule that is not active for this evaluator.
	if role == "admin" {
		evaluation.Summary = strings.TrimSpace(evaluation.Summary + " توجه: نقش «مدیر سیستم» دسترسی کامل می‌دهد؛ فقط اگر آگاهانه است ادامه بده.")
	}
	return evaluation
}

// evaluateSupervisorUserDelete is the read-only pre-delete preflight for one
// Users row. userByID()'s DELETE branch (main.go) is the only handler for the
// list page's "حذف" button. Its rules are:
//
//   - the caller must be an admin (sessionIsAdmin). That is a session fact the
//     evaluator cannot see; the writable handler still enforces it, and the
//     read-only live evaluate route already restricts access to the users tab;
//   - id_user 1 (the main admin) is protected and answers 400. Every other
//     user, including other admin accounts, inactive accounts and the account
//     of the caller (self), is not blocked by the handler;
//   - there is no active/inactive guard, field validation, dependency guard or
//     existence check. On SQLite the handler runs one
//     `DELETE FROM users WHERE id_user=?`; on Postgres it deletes the tenant's
//     public.operational_platform_users row and then the users row in one
//     transaction. Neither dialect explicitly deletes user_menu_access rows,
//     granted_by references or in-memory sessions for the deleted user.
//
// The handler answers success when zero rows match, so a missing row is a
// stale target and the coach reports GUIDE E-002 (USER_NOT_FOUND) instead of
// presenting it as a safe delete. The main admin is GUIDE E-002
// (PROTECTED_ADMIN) because the handler refuses it. A target is draft.ID, or
// draft.EditingID when ID is absent, because the list page sends the row id in
// the DELETE URL and the form bridge copies it into both. Delete mode ignores
// the create draft's username and role, exactly like the handler's DELETE
// branch.
//
// Only the SELECT below runs; no INSERT, UPDATE or DELETE is issued. A read
// error is G-002 UNKNOWN and the final delete remains the user's confirmed
// action and the writable handler's own decision.
func (a *app) evaluateSupervisorUserDelete(graph *supervisorgraph.Graph, draft supervisorUserDraft) supervisorEvaluation {
	targetID := draft.ID
	if targetID <= 0 {
		targetID = draft.EditingID
	}
	evaluation, _ := newSupervisorCoachEvaluation(graph, "users", "user.delete")
	if targetID <= 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "USER_NOT_FOUND",
			Message:    "شناسهٔ کاربر برای حذف مشخص نیست؛ کاربر موجود را از فهرست کاربران انتخاب کن و دوباره تلاش کن.",
			NextAction: &supervisorNext{Tab: "users", Label: "انتخاب کاربر برای حذف", Field: "id"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	// The handler checks id==1 before touching the database, so the protected
	// main admin is a GUIDE even if the draft also carries incomplete fields.
	if targetID == 1 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "PROTECTED_ADMIN",
			Message:    "ادمین اصلی (شناسهٔ ۱) قابل حذف نیست؛ handler حذف userByID این حساب را با خطای 400 رد می‌کند. کاربر دیگری را انتخاب کن.",
			Numbers:    map[string]float64{"id": 1, "delete_id": 1},
			NextAction: &supervisorNext{Tab: "users", Label: "انتخاب کاربر دیگر برای حذف", Field: "id"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	var username, role string
	var active int64
	err := a.queryRow(
		`SELECT COALESCE(username,''), COALESCE(role,''), COALESCE(is_active,1) FROM users WHERE id_user=?`,
		targetID).Scan(&username, &role, &active)
	switch {
	case err == nil:
	case errors.Is(err, sql.ErrNoRows):
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "USER_NOT_FOUND",
			Message:    fmt.Sprintf("کاربر در حال حذف با شناسهٔ %d پیدا نشد؛ احتمالاً قبلاً حذف شده است. فهرست کاربران را تازه‌سازی کن و کاربر موجود را دوباره برای حذف انتخاب کن.", targetID),
			Numbers:    map[string]float64{"id": float64(targetID), "delete_id": float64(targetID)},
			NextAction: &supervisorNext{Tab: "users", Label: "تازه‌سازی فهرست کاربران", Field: "id"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	default:
		addSupervisorUnknown(&evaluation, "خواندن کاربر در حال حذف انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	accountState := "active"
	accountStateFa := "فعال"
	if active != 1 {
		accountState = "inactive"
		accountStateFa = "غیرفعال"
	}

	setSupervisorStep(&evaluation, "draft_fields", "done",
		fmt.Sprintf("delete=true user_id=%d exists=true handler=userByID username=%s role=%s", targetID, username, role))
	// The DELETE route never reads the create draft's fields, so the create
	// username and role rules must not run here.
	setSupervisorStep(&evaluation, "role", "done",
		fmt.Sprintf("delete=true user_id=%d role=%s role_guard=not_applicable_for_delete handler_has_no_role_guard=true", targetID, role))
	// The handler has no active/inactive guard, protects only id 1 and does not
	// compare the target with the caller, so self and other admins stay ALLOW.
	setSupervisorStep(&evaluation, "access", "done",
		fmt.Sprintf("delete=true user_id=%d is_active=%d account_state=%s active_guard=none handler_has_no_active_guard=true self_guard=none admin_guard=id_only protected_admin_id=1 admin_role=%t handler_dependency_guard=none user_menu_access_cleanup=none session_cleanup=none",
			targetID, active, accountState, role == "admin"))
	finishSupervisorEvaluation(&evaluation)
	setSupervisorStep(&evaluation, "ready", "current",
		fmt.Sprintf("delete=true user_id=%d final_delete=user_confirmed handler_final_check=userByID awaits_handler=true; coach_deleted=false", targetID))

	summary := fmt.Sprintf("پیش‌بررسی حذف حساب کاربری شمارهٔ %d («%s»، نقش %s، %s): این کاربر وجود دارد. handler حذف کاربر (userByID) این مسیر را فقط برای مدیر سیستم اجرا می‌کند و تنها حساب محافظت‌شده شناسهٔ ۱ (ادمین اصلی) است؛ حذف حساب کاربر واردشده (self)، سایر حساب‌های مدیر یا حساب‌های غیرفعال را مسدود نمی‌کند و اعتبارسنجی فیلد، وضعیت فعال‌بودن یا وابستگی ندارد. ",
		targetID, username, role, accountStateFa)
	if a.dialect == "postgres" {
		summary += "در Postgres این حذف در یک تراکنش ابتدا ردیف public.operational_platform_users همان مستأجر را پاک می‌کند و سپس ردیف users را. "
	} else {
		summary += "handler فقط «DELETE FROM users WHERE id_user=?» را اجرا می‌کند. "
	}
	summary += "handler ردیف‌های user_menu_access، ارجاع‌های granted_by و نشست‌های کاربر حذف‌شده را پاک نمی‌کند."
	if role == "admin" {
		summary += " توجه: این حساب نقش «مدیر سیستم» دارد و دسترسی کامل می‌دهد؛ حذف آن ممکن است دسترسی مدیران سامانه را کم کند."
	}
	if active != 1 {
		summary += " توجه: این حساب غیرفعال است؛ handler برای غیرفعال‌بودن گاردی ندارد."
	}
	summary += " حذف نهایی فقط با تأیید خود کاربر و بررسی نهایی همان handler انجام می‌شود؛ جوجو فقط می‌خواند و چیزی حذف نمی‌کند."
	evaluation.Summary = summary
	return evaluation
}
