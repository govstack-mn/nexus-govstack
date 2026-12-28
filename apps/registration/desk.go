package main

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk"
)

// The staff's own page, for an installation where they do not come through the
// platform. They sign in where applicants do. One claim of theirs is the user
// name that they were provisioned with, so what they decide is under their own
// name, and whoever was not provisioned gets nothing.

const (
	// envDesk is the https address of the staff's page. Without it there is none.
	envDesk = "REGISTRATION_DESK_ADDRESS"
	// envDeskClaim is the claim that has the user name; email when it is not set.
	envDeskClaim = "REGISTRATION_DESK_CLAIM"
	// envDeskLogo is the page's picture, a path on its own address.
	envDeskLogo = "REGISTRATION_DESK_LOGO"
)

// door is a page that people sign in to.
type door struct {
	address string
	path    string
	cookie  string
}

func (g *registration) portalDoor() door { return door{g.address(), "/portal", "session"} }

func deskDoor() door {
	return door{strings.TrimRight(os.Getenv(envDesk), "/"), "/desk", "desk"}
}

func (d door) callback() string { return d.address + d.path + "/callback" }

// key is what a session is stored under. That of one door is nothing at the other.
func (d door) key(id string) []byte {
	if d.path == "/portal" {
		return hashed(id)
	}
	return hashed(d.path + "\x00" + id)
}

func deskClaim() string {
	if name := strings.TrimSpace(os.Getenv(envDeskClaim)); name != "" {
		return name
	}
	return "email"
}

func (g *registration) deskRoutes(pages fs.FS) {
	r := g.Router
	page := portalPage(pages, "desk.html", envDeskLogo)
	r.Get("/desk", func(w http.ResponseWriter, r *http.Request) {
		if deskDoor().address == "" {
			blocksdk.Fail(w, http.StatusNotFound, "NOT_FOUND", "the staff have no page of their own here")
			return
		}
		page(w, r)
	})
	r.Get("/desk/signin", g.open(func(r request) (any, error) { return g.startSignIn(r, deskDoor()) }))
	r.Get("/desk/callback", g.open(func(r request) (any, error) { return g.finishSignIn(r, deskDoor()) }))
	r.Get("/desk/api/me", g.open(g.deskMe))
	r.Post("/desk/api/signout", g.within(deskDoor, func(r request) (any, error) { return g.signOut(r, deskDoor()) }))
	if !g.HasAdmins() { // otherwise the platform's tab has them already
		files, _ := fs.Sub(web, "web")
		r.Get("/web/*", http.StripPrefix("/web/", http.FileServerFS(files)).ServeHTTP)
	}
}

// staff is for the desks: a system by its key, a member of the workspace, or
// somebody signed in at the staff's own page.
func (g *registration) staff(h handler) http.HandlerFunc {
	others, own := g.RouteMembers(permProcess, h), g.within(deskDoor, func(r request) (any, error) {
		claims, _ := r.Context().Value(claimsKey{}).(map[string]any)
		name, _ := claims[deskClaim()].(string)
		if name == "" {
			return nil, forbidden("the sign-in did not say who this is")
		}
		r.By = who{Actor: ownDesk, Person: name}
		return h(r)
	})
	return func(w http.ResponseWriter, r *http.Request) {
		if deskDoor().address != "" && r.Header.Get("Authorization") == "" {
			own(w, r)
			return
		}
		others(w, r)
	}
}

// ownDesk is who acts in the log when the staff's own page does.
const ownDesk = "desk"

func (g *registration) deskMe(r request) (any, error) {
	claims, err := g.session(r.Request, deskDoor())
	if err != nil {
		return nil, err
	}
	set, err := g.settings(r.Context(), g.DB())
	if err != nil {
		return nil, err
	}
	out := map[string]any{"signedIn": claims != nil, "signIn": set.SignIn != nil && deskDoor().address != "", "staff": false}
	if claims == nil {
		return out, nil
	}
	name, _ := claims[deskClaim()].(string)
	out["name"], out["userName"] = claims["name"], name
	if name == "" {
		return out, nil
	}
	r.By = who{Actor: ownDesk, Person: name}
	p, err := g.Person(r, g.DB())
	var refused problem
	if errors.As(err, &refused) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	out["staff"], out["name"] = true, p.Name
	return out, nil
}

// self are the fingerprints of whoever is signed in at the staff's page, as an
// applicant: they do not get to see or decide what they applied for themselves,
// or what is of somebody that they act for. Nil when another system says who is
// there, which knows its people by other names.
func (g *registration) self(r request) [][]byte {
	if r.By.Actor != ownDesk {
		return nil
	}
	claims, _ := r.Context().Value(claimsKey{}).(map[string]any)
	sub, _ := claims["sub"].(string)
	return g.prints(applicant{id: sub, claims: claims})
}

// within is for whoever is signed in at a door.
func (g *registration) within(at func() door, h handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Header.Get(headerPortal) == "" {
			blocksdk.Fail(w, http.StatusForbidden, "FORBIDDEN", headerPortal+" is missing")
			return
		}
		claims, err := g.session(r, at())
		if err != nil {
			blocksdk.Broken(w, r, err)
			return
		}
		sub, _ := claims["sub"].(string)
		if sub == "" {
			blocksdk.Fail(w, http.StatusUnauthorized, "SIGN_IN", "nobody is signed in")
			return
		}
		if !g.paces.within(sub, time.Now()) {
			blocksdk.TooMany(w)
			return
		}
		r = r.WithContext(context.WithValue(r.Context(), claimsKey{}, claims))
		g.Answer(request{Request: r, W: w, By: who{Actor: ownPortal, Person: sub}}, h)
	}
}

// own is for whoever is signed in at the portal.
func (g *registration) own(h handler) http.HandlerFunc { return g.within(g.portalDoor, h) }
