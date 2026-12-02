// The grant model is ported from sipeed/NanoKVM (server/authn/permissions.go,
// commit 509a22f6, PR #958) and changed for IronKVM: reboot and SSH are grants
// of their own, VPN covers every VPN add-on, an account without stored grants
// keeps what the user role always had, and every account may watch.
// Copyright (c) Sipeed. Licensed under the GNU General Public License v3.0.

package authn

import (
	"fmt"
	"slices"
)

// Grant is something an administrator may let an account with the user role
// do. An administrator may do everything, and a viewer may only watch,
// whatever grants either holds. middleware/grant_policy.go lists the routes
// each grant opens.
type Grant string

const (
	GrantConsoleView    Grant = "console.view"
	GrantConsoleControl Grant = "console.control"
	GrantPower          Grant = "power"
	GrantMediumAttach   Grant = "medium.attach"
	GrantLibraryRead    Grant = "library.read"
	GrantLibraryWrite   Grant = "library.write"
	GrantTerminal       Grant = "terminal"
	GrantDevice         Grant = "device"
	GrantReboot         Grant = "reboot"
	GrantSSH            Grant = "ssh"
	GrantNetwork        Grant = "network"
	GrantUpdate         Grant = "update"
	GrantMCP            Grant = "mcp"
	GrantVPN            Grant = "vpn"
	GrantAI             Grant = "ai"
)

// GrantInfo is one entry of the grant catalog. Group names the section the
// account editor shows it in. FullControl marks a grant that amounts to
// control of the device: a root shell or a way to one, an agent that types on
// the host, or a way in from another network.
type GrantInfo struct {
	ID          Grant   `json:"id"`
	Group       string  `json:"group"`
	FullControl bool    `json:"fullControl,omitempty"`
	Implies     []Grant `json:"implies,omitempty"`
	// Always marks a grant every account holds.
	Always bool `json:"always,omitempty"`
}

// grantCatalog is every grant, in the order the account editor shows them.
var grantCatalog = []GrantInfo{
	{ID: GrantConsoleView, Group: "console", Always: true},
	{ID: GrantConsoleControl, Group: "console"},
	{ID: GrantPower, Group: "target"},
	{ID: GrantMediumAttach, Group: "target", Implies: []Grant{GrantLibraryRead}},
	{ID: GrantLibraryRead, Group: "library"},
	{ID: GrantLibraryWrite, Group: "library", Implies: []Grant{GrantLibraryRead}},
	{ID: GrantTerminal, Group: "host", FullControl: true},
	{ID: GrantDevice, Group: "host"},
	{ID: GrantReboot, Group: "host"},
	{ID: GrantSSH, Group: "host", FullControl: true},
	{ID: GrantNetwork, Group: "host", FullControl: true},
	{ID: GrantUpdate, Group: "host", FullControl: true},
	{ID: GrantMCP, Group: "services", FullControl: true},
	{ID: GrantVPN, Group: "services", FullControl: true},
	{ID: GrantAI, Group: "services", FullControl: true},
}

// defaultGrants is what the user role could do before there were grants. An
// account with none stored, which is every account older servers wrote, has
// these.
var defaultGrants = []Grant{GrantConsoleView, GrantConsoleControl, GrantPower}

// GrantCatalog returns the catalog, in display order.
func GrantCatalog() []GrantInfo {
	catalog := slices.Clone(grantCatalog)
	for index := range catalog {
		catalog[index].Implies = slices.Clone(catalog[index].Implies)
	}
	return catalog
}

// DefaultGrants returns the grants of an account that has none stored.
func DefaultGrants() []Grant {
	return slices.Clone(defaultGrants)
}

// ValidateGrants refuses grants that do not exist and duplicates. It is for
// grants in a request: a stored grant this server does not know is kept, and
// opens nothing.
func ValidateGrants(grants []Grant) error {
	seen := make(map[Grant]struct{}, len(grants))
	for _, grant := range grants {
		if !slices.ContainsFunc(grantCatalog, func(info GrantInfo) bool { return info.ID == grant }) {
			return fmt.Errorf("unknown grant: %q", grant)
		}
		if _, exists := seen[grant]; exists {
			return fmt.Errorf("duplicate grant: %q", grant)
		}
		seen[grant] = struct{}{}
	}
	return nil
}

// effectiveGrants is the stored set with what it implies and what every
// account holds, in catalog order. A nil set, none stored, is the default one.
func effectiveGrants(stored []Grant) []Grant {
	if stored == nil {
		stored = defaultGrants
	}
	held := make(map[Grant]struct{}, len(grantCatalog))
	for _, info := range grantCatalog {
		if info.Always || slices.Contains(stored, info.ID) {
			held[info.ID] = struct{}{}
			for _, implied := range info.Implies {
				held[implied] = struct{}{}
			}
		}
	}
	grants := make([]Grant, 0, len(held))
	for _, info := range grantCatalog {
		if _, ok := held[info.ID]; ok {
			grants = append(grants, info.ID)
		}
	}
	return grants
}

// EffectiveGrants returns what an account may do: everything for an
// administrator, watching for a viewer, and the stored grants with what they
// imply for a user.
func (u *User) EffectiveGrants() []Grant {
	switch u.Role {
	case RoleAdmin:
		grants := make([]Grant, 0, len(grantCatalog))
		for _, info := range grantCatalog {
			grants = append(grants, info.ID)
		}
		return grants
	case RoleUser:
		return effectiveGrants(u.Grants)
	default:
		return []Grant{GrantConsoleView}
	}
}

// Can reports whether an account may do what a grant names.
func (u *User) Can(grant Grant) bool {
	return slices.Contains(u.EffectiveGrants(), grant)
}

// lacksDefaultGrant reports whether the account may do less than the user role
// always could. See toDisk.
func (u *User) lacksDefaultGrant() bool {
	if u.Role != RoleUser {
		return false
	}
	held := u.EffectiveGrants()
	return slices.ContainsFunc(defaultGrants, func(grant Grant) bool { return !slices.Contains(held, grant) })
}
