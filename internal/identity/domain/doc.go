// Package domain holds the rules of identity: accounts, households,
// memberships, invitations, sessions and password reset (UC-01 to UC-04).
//
// Entities keep their state private and change it only through methods that
// uphold the rules. Each has a State struct with plain exported fields:
// RestoreX(state) rebuilds an entity loaded from storage and State() reads it
// back, so persistence needs no access to private fields.
//
// Nothing here reads the clock or the database. Rules that depend on other
// rows take them as parameters; the caller must hold the lock that keeps
// those rows from changing.
package domain
