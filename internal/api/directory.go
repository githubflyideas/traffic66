package api

import "net/http"

// Signing in from a directory (LDAP or Active Directory) is a part that
// is compiled in separately. This file is the whole of what the rest of
// the API knows about it: two hooks, nil where that part is not built,
// and the marks a directory session carries.
//
// A directory account is never in the password file. Its name is checked
// by the directory at each sign-in, and again while the session lasts,
// so somebody disabled or taken out of the group there loses their
// session here too. A name that is also a local account always means the
// local one: the directory is asked only about names this installation
// does not know, so no directory entry can stand in for the
// administrator or a read-only account.

// DirResult is the directory's answer about one person.
type DirResult int

const (
	DirRefused     DirResult = iota // wrong password, not found, not in the group, or not allowed now
	DirMember                       // may sign in
	DirAdmin                        // may sign in and change the installation
	DirUnavailable                  // the directory could not be asked
)

// extLogin checks a name and password against the directory. It is only
// asked about names that are not local accounts. With DirMember or
// DirAdmin it also returns the name the directory knows the person by
// (a directory matches names without regard to case, and may accept
// alice@corp.example for alice), so one person is one session name and
// one seat however they typed it.
var extLogin func(s *Server, r *http.Request, user, password string) (name string, res DirResult)

// extRecheck says whether a signed-in directory user may still use the
// installation, and as what. It is called on every request a directory
// session makes, so it must answer from a cache most of the time.
// DirUnavailable keeps the session as it was: a directory that cannot be
// reached for a moment does not sign everybody out.
var extRecheck func(s *Server, user string) DirResult

// dirKey marks a request made by a directory session; the value says
// whether that person is a directory administrator.
type dirKey struct{}

// dirUser reports whether the request was made by a directory session,
// and whether that session may change the installation.
func dirUser(r *http.Request) (isDir, admin bool) {
	a, ok := r.Context().Value(dirKey{}).(bool)
	return ok, a
}

// localName reports whether name is taken here, by a local account or a
// read-only role, so the directory must not be asked about it.
func (s *Server) localName(name string) bool {
	if s.hasUser(name) {
		return true
	}
	if _, ok := s.roRole(name); ok {
		return true
	}
	if _, ok := s.Users[name]; ok {
		return true
	}
	return s.Exists != nil && s.Exists(name)
}
