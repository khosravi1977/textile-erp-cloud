package main

import (
	"fmt"
	"strings"

	"textile-operational-cycle/internal/supervisorgraph"
)

// supervisorUserDraft mirrors the fields the Users form sends for pre-save
// guidance on the "users" surface (W-S05). It deliberately has no password
// field: JoJo never receives, reads, logs or returns a password and does not
// evaluate one. The regular users() POST remains the only place that accepts
// and hashes a password.
type supervisorUserDraft struct {
	ID        int64  `json:"id"`
	EditingID int64  `json:"editing_id"`
	Username  string `json:"username"`
	Role      string `json:"role"`
}

// supervisorUserRoles are the four options of the UsersManager role select
// (web/src/App.jsx) and the keys of its roleName() map. The order is also the
// order shown in the role guidance message.
var supervisorUserRoles = []string{"admin", "manager", "operator", "viewer"}

// supervisorUserRoleValid reports whether role is one of the UsersManager
// values. Comparison is exact: the handler stores the submitted string as-is
// and only "admin" (lower case) receives admin access. A blank role is filled
// with the form default before this check runs.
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
//   - role must be one of the four UsersManager options. A blank role uses the
//     form default "operator";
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
		role = "operator"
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

	fieldEvidence := fmt.Sprintf("fields=complete username=%s role=%s", username, role)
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
