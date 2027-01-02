package ui

import (
	"context"
	"strings"

	"solian/internal/network"

	"src.solsynth.dev/islandui/iuf/ui"
)

// timelineLookup caches public account and realm records fetched for timeline
// events that only carry ids. The records arrive asynchronously and cards read
// the signals through ui.Dynamic, so a late response repaints only that card.
type timelineLookup struct {
	accounts map[string]*ui.Signal[*network.Account]
	realms   map[string]*ui.Signal[*network.Realm]
}

func (l *timelineLookup) accountSignal(id string) *ui.Signal[*network.Account] {
	if l.accounts == nil {
		l.accounts = map[string]*ui.Signal[*network.Account]{}
	}
	sig := l.accounts[id]
	if sig == nil {
		sig = ui.NewSignal[*network.Account](nil)
		l.accounts[id] = sig
	}
	return sig
}

func (l *timelineLookup) realmSignal(slug string) *ui.Signal[*network.Realm] {
	if l.realms == nil {
		l.realms = map[string]*ui.Signal[*network.Realm]{}
	}
	sig := l.realms[slug]
	if sig == nil {
		sig = ui.NewSignal[*network.Realm](nil)
		l.realms[slug] = sig
	}
	return sig
}

// accountLookupSignal returns the shared signal for an event actor's account
// id, fetching the public record once when neither the session nor friends
// already know it. It returns nil when the actor is already known or the
// source cannot fetch by id.
func (t *timeline) accountLookupSignal(id string) *ui.Signal[*network.Account] {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil
	}
	if sig := t.lookup.accounts[id]; sig != nil {
		return sig
	}
	if t.resolveAccount(id, nil) != nil {
		return nil
	}
	src, ok := t.owner.querySource().(AccountLookupSource)
	if !ok {
		return nil
	}
	sig := t.lookup.accountSignal(id)
	c := t.c
	if c == nil {
		return sig
	}
	go func() {
		acc, err := src.GetAccountByID(context.Background(), id)
		if err != nil {
			return
		}
		converted := accountFromPublic(acc)
		if converted == nil {
			return
		}
		c.Post(func() { sig.Set(converted) })
	}()
	return sig
}

// realmLookupSignal returns the shared signal for a realm's full public record
// by slug. Service events only embed the realm's name and slug, so the card
// fetches the picture and description once per realm.
func (t *timeline) realmLookupSignal(slug string) *ui.Signal[*network.Realm] {
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return nil
	}
	if sig := t.lookup.realms[slug]; sig != nil {
		return sig
	}
	src, ok := t.owner.querySource().(RealmSource)
	if !ok {
		return nil
	}
	sig := t.lookup.realmSignal(slug)
	c := t.c
	if c == nil {
		return sig
	}
	go func() {
		realm, err := src.GetRealm(context.Background(), slug)
		if err != nil || (realm.ID == "" && realm.Slug == "" && realm.Name == "") {
			return
		}
		fetched := realm
		c.Post(func() { sig.Set(&fetched) })
	}()
	return sig
}

func accountFromPublic(p network.PublicAccount) *network.Account {
	if strings.TrimSpace(p.ID) == "" && strings.TrimSpace(p.Name) == "" && strings.TrimSpace(p.Nick) == "" {
		return nil
	}
	acc := &network.Account{
		ID:               p.ID,
		Name:             p.Name,
		Nick:             p.Nick,
		AutomatedID:      p.AutomatedID,
		PerkSubscription: p.PerkSubscription,
	}
	if p.Profile != nil {
		acc.Profile = &network.AccountProfile{
			Bio:           p.Profile.Bio,
			Picture:       p.Profile.Picture,
			Background:    p.Profile.Background,
			LastSeenAt:    p.Profile.LastSeenAt,
			UsernameColor: p.Profile.UsernameColor,
			Verification:  p.Profile.Verification,
			ActiveBadge:   p.Profile.ActiveBadge,
		}
	}
	return acc
}
