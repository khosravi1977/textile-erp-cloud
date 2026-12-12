package main

import (
	"net/http"
	"strings"
)

// requireAdminMenu protects tenant administration surfaces that can create
// privileged accounts or grant access to sensitive modules. A delegated menu
// grant alone must not confer administrative authority.
func (a *app) requireAdminMenu(menuKey string, next http.HandlerFunc) http.HandlerFunc {
	return a.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		session, ok := a.currentSession(r)
		if !ok {
			fail(w, http.StatusUnauthorized, "نشست شما معتبر نیست. دوباره وارد شوید.")
			return
		}
		if !strings.EqualFold(strings.TrimSpace(session.Role), "admin") {
			fail(w, http.StatusForbidden, "مدیریت کاربران و مجوزهای سامانه فقط برای مدیر سامانه مجاز است")
			return
		}
		if session.Portal {
			if menuKey == "users" || (!session.MenuKeys["*"] && !session.MenuKeys[menuKey]) {
				fail(w, http.StatusForbidden, "این دسترسی فقط از بخش مدیریت کاربران مرکزی تعیین می‌شود.")
				return
			}
			next(w, r)
			return
		}
		allowed, err := a.userHasMenuAccess(session.UserID, session.Role, menuKey)
		if err != nil {
			fail(w, http.StatusInternalServerError, err.Error())
			return
		}
		if !allowed {
			fail(w, http.StatusForbidden, "شما به این بخش دسترسی ندارید.")
			return
		}
		next(w, r)
	})
}
