package token

import (
	"fmt"
	"math"
	"strings"
	"time"
)

type addFlag func(level, title, detail string)

// list joins names as a sentence does: "a, b or c".
func list(xs []string) string {
	if len(xs) < 2 {
		return strings.Join(xs, "")
	}
	return strings.Join(xs[:len(xs)-1], ", ") + " or " + xs[len(xs)-1]
}

// notSaid puts the powers GoPlus didn't report on the list of gaps. A field it
// leaves out is unknown, not a "no".
func (r *Report) notSaid(powers []string) {
	if len(powers) > 0 {
		r.missed("Some of the coin's rules", "The security service didn't say whether "+list(powers)+". Treat each as possible.")
	}
}

// solanaRules reads the powers a Solana token's owner kept.
func (r *Report) solanaRules(g map[string]any, add addFlag) {
	var unknown []string
	switch statusText(g, "mintable") {
	case "1":
		add("red", "Creator can mint new tokens", "The mint authority is still active, so new supply can be created at any time, diluting every holder.")
	case "0":
		add("green", "Supply is fixed", "Mint authority revoked: no one can create more tokens.")
	default:
		unknown = append(unknown, "new coins can be made")
	}
	switch statusText(g, "freezable") {
	case "1":
		add("red", "Your tokens can be frozen", "A freeze authority exists: the controller can freeze token accounts, so you could be unable to sell.")
	case "0":
		add("green", "No freeze authority", "No one can freeze holders' tokens.")
	default:
		unknown = append(unknown, "your coins can be frozen")
	}
	for _, c := range []struct{ key, level, title, detail, unknown string }{
		{"closable", "red", "Token accounts can be closed", "An authority can close accounts holding this token.", "accounts can be closed"},
		{"balance_mutable_authority", "red", "Balances can be changed", "An authority can modify holder balances.", "balances can be changed"},
		{"transfer_hook_upgradable", "amber", "Transfer rules can be changed later", "An authority can add or change a transfer hook, which could later restrict selling.", "rules on transfers can be added later"},
		{"transfer_fee_upgradable", "amber", "A transfer fee can be added later", "An authority can set a fee on every transfer, your sales included.", "a transfer fee can be added later"},
		{"metadata_mutable", "amber", "Name and logo can be changed", "The metadata is still editable. Harmless on its own, but a common tool for rebranding after a rug.", ""},
	} {
		switch {
		case status(g, c.key):
			add(c.level, c.title, c.detail)
		case statusText(g, c.key) == "" && c.unknown != "":
			unknown = append(unknown, c.unknown)
		}
	}
	switch str(g, "non_transferable") {
	case "1":
		add("red", "Non-transferable token", "This token cannot be transferred, so you could not sell it.")
	case "":
		unknown = append(unknown, "it can be transferred at all")
	}
	if str(g, "default_account_state") == "2" {
		add("red", "New wallets start frozen", "Anyone who buys can't move the coins until the controller unfreezes them.")
	}
	if tf, ok := g["transfer_fee"].(map[string]any); !ok {
		unknown = append(unknown, "transfers carry a fee")
	} else if len(tf) > 0 {
		add("amber", "Transfer fee", "Every transfer pays a fee to the token's controller, which also hits your sells.")
	}
	if hooks, ok := g["transfer_hook"].([]any); !ok {
		unknown = append(unknown, "transfers run outside code")
	} else if len(hooks) > 0 {
		add("amber", "Transfer hook", "Transfers run external code that could block or tax sells.")
	}
	r.notSaid(unknown)
	r.poolLock(g, false)
}

// evmRules reads the powers in an Ethereum or Base contract.
func (r *Report) evmRules(g map[string]any, add addFlag) {
	yes := func(k string) bool { return str(g, k) == "1" }
	var unknown []string
	silent := func(key, say string) {
		if str(g, key) == "" {
			unknown = append(unknown, say)
		}
	}
	switch {
	case yes("is_honeypot") || yes("cannot_sell_all"):
		add("red", "Honeypot: you may not be able to sell", "A simulated sell failed or is restricted. This is the classic meme-coin scam.")
	case str(g, "is_honeypot") == "":
		r.missed("Whether you could sell it", "The security service has no simulated sale for this coin, so nobody has confirmed you could sell it.")
	default:
		silent("cannot_sell_all", "you could sell all of it at once")
	}
	if yes("cannot_buy") {
		add("red", "Buying is blocked", "The contract currently blocks purchases.")
	}
	var taxes []string
	for _, t := range []struct{ key, label string }{{"buy_tax", "Buy"}, {"sell_tax", "Sell"}} {
		v := num(str(g, t.key))
		if math.IsNaN(v) {
			taxes = append(taxes, strings.ToLower(t.label)+"ing")
			continue
		}
		if t.key == "sell_tax" {
			r.sellTax = math.Min(1, math.Max(0, v))
		}
		if v > 0 {
			level := "amber"
			if v > 0.10 {
				level = "red"
			}
			add(level, fmt.Sprintf("%s tax %.0f%%", t.label, 100*v), "Taken on every trade. High or changeable taxes are a common trap.")
		}
	}
	if len(taxes) > 0 {
		unknown = append(unknown, list(taxes)+" is taxed")
	}

	// GoPlus sends an empty owner when there is none, and leaves the field out
	// when it couldn't tell (unverified code, for example).
	owner, ownerKnown := g["owner_address"].(string)
	renounced := ownerKnown && (owner == "" || isBurn(owner))
	// Owner-only powers matter only while someone owns the contract: after a
	// genuine renounce they exist in the code but nobody can use them. A
	// replaceable contract answers to whoever can replace it, owner or not.
	trulyRenounced := renounced && str(g, "hidden_owner") == "0" && str(g, "can_take_back_ownership") == "0" && str(g, "is_proxy") == "0"
	if yes("is_mintable") {
		level := "amber"
		if !renounced {
			level = "red"
		}
		add(level, "Contract can mint new tokens", "New supply can be created, diluting holders.")
	}
	switch {
	case !ownerKnown:
		unknown = append(unknown, "someone still controls the contract")
	case !renounced:
		add("amber", "Owner still controls the contract", "Ownership is not renounced. Combined with any other permission below, the owner can change the rules.")
	case trulyRenounced:
		add("green", "Ownership renounced", "No owner can change the contract.")
	}
	for _, c := range []struct{ key, level, title, detail, unknown string }{
		{"hidden_owner", "red", "Hidden owner", "Control is held by an address that isn't visible as the owner.", "it has a hidden owner"},
		{"can_take_back_ownership", "red", "Ownership can be reclaimed", "Renounced ownership can be taken back.", "ownership can be taken back"},
		{"selfdestruct", "red", "Self-destruct", "The contract can be destroyed.", "it can be destroyed"},
		{"external_call", "amber", "External calls", "The contract calls other contracts during transfers.", "transfers run outside code"},
		{"is_proxy", "amber", "Upgradeable (proxy) contract", "The code can be replaced later, even if the contract shows no owner.", "its code can be replaced"},
	} {
		if yes(c.key) {
			add(c.level, c.title, c.detail)
		}
		silent(c.key, c.unknown)
	}
	silent("is_mintable", "new coins can be made")
	for _, c := range []struct{ key, level, title, detail, unknown string }{
		{"transfer_pausable", "red", "Trading can be paused", "The owner can stop all transfers, so you could be stuck.", "trading can be paused"},
		{"is_blacklisted", "red", "Blacklist function", "Specific wallets can be blocked from selling.", "wallets can be blocked"},
		{"slippage_modifiable", "red", "Taxes can be changed", "The owner can raise buy/sell taxes at any time, up to 100%.", "taxes can be raised"},
		{"personal_slippage_modifiable", "red", "Per-wallet taxes", "Different wallets can be charged different taxes.", "some wallets can be taxed more"},
		{"trading_cooldown", "amber", "Trading cooldown", "Limits how often a wallet can trade.", "there is a wait between trades"},
	} {
		switch {
		case !yes(c.key):
			silent(c.key, c.unknown)
		case trulyRenounced:
			add("green", c.title+" (disabled)", "This power exists in the code, but ownership is renounced, so no one can use it.")
		default:
			add(c.level, c.title, c.detail)
		}
	}
	switch str(g, "is_open_source") {
	case "0":
		add("red", "Contract code is not verified", "Nobody can check what the contract does.")
	case "1":
		add("green", "Contract code is verified", "The source code is public, so anyone can read it. That doesn't make it harmless.")
	default:
		unknown = append(unknown, "the code is public")
	}
	if n := num(str(g, "honeypot_with_same_creator")); n > 0 {
		add("amber", fmt.Sprintf("Creator linked to %.0f honeypot(s)", n), "GoPlus associates the creating wallet with earlier honeypot tokens. Treat with suspicion.")
	}
	r.notSaid(unknown)
	r.poolLock(g, trulyRenounced && yes("is_open_source"))
}

// poolLock is the share of the main pool's tokens locked or burned. It means
// something only for ordinary pools: positions in concentrated ones are owned
// one by one. GoPlus lists the owners of one pool, so it must be the main one.
func (r *Report) poolLock(g map[string]any, ownerless bool) {
	lps, _ := g["lp_holders"].([]any)
	if len(lps) == 0 || r.poolType != kindFormula {
		return
	}
	locked, selfHeld := 0.0, 0.0
	for _, l := range lps {
		m, _ := l.(map[string]any)
		if nfts, _ := m["NFT_list"].([]any); len(nfts) > 0 {
			return // the list is about a concentrated pool
		}
		p, addr := num(str(m, "percent")), str(m, "address")
		if addr == "" {
			addr = str(m, "account")
		}
		switch {
		case math.IsNaN(p):
		case isBurn(addr):
			locked += p
		case m["is_locked"] == float64(1) && r.stillLocked(m):
			locked += p
		case strings.EqualFold(addr, r.Address) && ownerless:
			// Pool tokens sent to the token's own contract: with verified
			// code and no owner there is nobody to withdraw them, so they are
			// as good as burned (e.g. PEPE).
			locked += p
			selfHeld += p
		}
	}
	if r.LPLocked != nil { // Solana: the burned share is known already
		locked = math.Max(locked, *r.LPLocked)
	}
	r.LPLocked = &locked
	if selfHeld > 0.01 {
		r.Notes = append(r.Notes, fmt.Sprintf("%.1f%% of the pool tokens sit in the token's own contract. With verified code and renounced ownership nobody can withdraw them, so they are counted as locked.", 100*selfHeld))
	}
}

// stillLocked reads when a lock ends: one that has ended isn't a lock.
func (r *Report) stillLocked(m map[string]any) bool {
	details, _ := m["locked_detail"].([]any)
	last := time.Time{}
	for _, d := range details {
		dm, _ := d.(map[string]any)
		if t, err := time.Parse(time.RFC3339, str(dm, "end_time")); err == nil && t.After(last) {
			last = t
		}
	}
	switch {
	case last.IsZero():
		r.lockNoDate = true
	case last.Before(time.Now()):
		return false
	case r.lockEnds.IsZero() || last.Before(r.lockEnds):
		r.lockEnds = last
	}
	return true
}
