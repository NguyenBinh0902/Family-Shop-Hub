package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"familyshop-hub/internal/platform/httpapi"
)

func (e *env) entityPath(p person, rest string) string {
	return "/households/" + p.household + "/business-entities" + rest
}

func (e *env) createEntity(p person, body map[string]any) httpapi.BusinessEntity {
	e.t.Helper()
	r := e.do("POST", e.entityPath(p, ""), p.token, body)
	r.want(http.StatusCreated, "")
	return decodeEntity(e.t, r)
}

func decodeEntity(t *testing.T, r response) httpapi.BusinessEntity {
	t.Helper()
	var out httpapi.BusinessEntity
	if err := json.Unmarshal(r.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %s: %v", r.Body, err)
	}
	return out
}

func TestEntities_UC05_CreateWithoutTaxCode(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	ent := e.createEntity(boss, map[string]any{"legalName": " HKD Nguyễn ", "ownerName": "Nguyễn Văn A", "address": " 1 Lê Lợi "})
	if ent.Address != "1 Lê Lợi" || ent.LegalName != "HKD Nguyễn" || !ent.MissingTaxCode || ent.TaxCode != nil || len(ent.BankAccounts) != 0 {
		t.Errorf("entity = %+v", ent)
	}
	r := e.do("GET", e.entityPath(boss, ""), boss.token, nil)
	r.want(http.StatusOK, "")
	if !strings.Contains(r.Body.String(), `"missingTaxCode":true`) {
		t.Errorf("list = %s", r.Body)
	}
	if got := e.scalar("SELECT concat(action, ' ', after->>'legalName') FROM audit_logs WHERE target_type = 'business_entity'"); got != "business_entity.created HKD Nguyễn" {
		t.Errorf("BR-26: %s", got)
	}
}

func TestEntities_UC05_Validation(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	r := e.do("POST", e.entityPath(boss, ""), boss.token, map[string]any{"legalName": "", "ownerName": "", "taxCode": "0123-456"})
	r.want(http.StatusUnprocessableEntity, "VALIDATION")
	for _, f := range []string{"legalName", "ownerName", "taxCode"} {
		if !strings.Contains(r.Body.String(), `"field":"`+f+`"`) {
			t.Errorf("no error for %s: %s", f, r.Body)
		}
	}
	if n := e.scalar("SELECT count(*) FROM business_entities"); n != "0" {
		t.Errorf("%s entities created", n)
	}
}

func TestEntities_UC05_TaxCodeChangeIsAudited(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	ent := e.createEntity(boss, map[string]any{"legalName": "HKD", "ownerName": "A"})
	body := map[string]any{"legalName": "HKD", "ownerName": "A", "taxCode": "0123456789"}
	r := e.do("PUT", e.entityPath(boss, "/"+ent.Id.String()), boss.token, body)
	r.want(http.StatusOK, "")
	if got := decodeEntity(t, r); got.MissingTaxCode || got.TaxCode == nil || *got.TaxCode != "0123456789" {
		t.Errorf("after update: %+v", got)
	}
	e.do("PUT", e.entityPath(boss, "/"+ent.Id.String()), boss.token, map[string]any{"legalName": "HKD", "ownerName": "A", "taxCode": "0123456789", "address": "Mới"}).
		want(http.StatusOK, "")
	if got := e.scalar("SELECT address FROM business_entities"); got != "Mới" {
		t.Errorf("address = %q", got)
	}
	e.do("PUT", e.entityPath(boss, "/"+ent.Id.String()), boss.token, body).want(http.StatusOK, "")
	if got := e.scalar(`SELECT concat(before->>'taxCode', '>', after->>'taxCode', ' ', actor_id = $1::uuid)
		FROM audit_logs WHERE action = 'business_entity.updated' ORDER BY id LIMIT 1`, boss.id); got != ">0123456789 t" {
		t.Errorf("UC-05: tax code audit = %q", got)
	}
	// Saving the same values writes no entry.
	e.do("PUT", e.entityPath(boss, "/"+ent.Id.String()), boss.token, body).want(http.StatusOK, "")
	if n := e.scalar("SELECT count(*) FROM audit_logs WHERE action = 'business_entity.updated'"); n != "3" {
		t.Errorf("%s update entries, want 3", n)
	}
}

func TestEntities_TAX02_AccountsAndWallets(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	ent := e.createEntity(boss, map[string]any{"legalName": "HKD", "ownerName": "A"})
	base := e.entityPath(boss, "/"+ent.Id.String())

	r := e.do("POST", base+"/bank-accounts", boss.token, map[string]any{"bankName": "VCB", "accountNumber": "0123 4567 89", "accountHolder": "NGUYEN VAN A"})
	r.want(http.StatusCreated, "")
	acc := decodeEntity(t, r).BankAccounts[0]
	if acc.AccountNumber != "0123456789" || !acc.Active {
		t.Errorf("account = %+v", acc)
	}
	e.do("POST", base+"/bank-accounts", boss.token, map[string]any{"bankName": "VCB", "accountNumber": "12", "accountHolder": "A"}).
		want(http.StatusUnprocessableEntity, "VALIDATION")
	e.do("PUT", base+"/bank-accounts/"+acc.Id.String(), boss.token, map[string]any{"bankName": "ACB", "accountNumber": "999999", "accountHolder": "A"}).
		want(http.StatusOK, "")

	// UC-05: retiring keeps the record readable.
	r = e.do("DELETE", base+"/bank-accounts/"+acc.Id.String(), boss.token, nil)
	r.want(http.StatusOK, "")
	if got := decodeEntity(t, r).BankAccounts; len(got) != 1 || got[0].Active || got[0].BankName != "ACB" {
		t.Errorf("after deactivate: %+v", got)
	}
	e.do("PUT", base+"/bank-accounts/"+acc.Id.String(), boss.token, map[string]any{"bankName": "X", "accountNumber": "1234", "accountHolder": "A"}).
		want(http.StatusConflict, "ACCOUNT_INACTIVE")
	e.do("DELETE", base+"/bank-accounts/"+acc.Id.String(), boss.token, nil).want(http.StatusOK, "") // twice: nothing changes

	r = e.do("POST", base+"/wallets", boss.token, map[string]any{"provider": "MoMo", "account": "0901234567"})
	r.want(http.StatusCreated, "")
	w := decodeEntity(t, r).Wallets[0]
	e.do("PUT", base+"/wallets/"+w.Id.String(), boss.token, map[string]any{"provider": "ZaloPay", "account": "x"}).want(http.StatusOK, "")
	e.do("DELETE", base+"/wallets/"+w.Id.String(), boss.token, nil).want(http.StatusOK, "")
	e.do("PUT", base+"/wallets/"+w.Id.String(), boss.token, map[string]any{"provider": "MoMo", "account": "x"}).
		want(http.StatusConflict, "ACCOUNT_INACTIVE")
	e.do("DELETE", base+"/wallets/"+e.scalar("SELECT gen_random_uuid()"), boss.token, nil).want(http.StatusNotFound, "ACCOUNT_NOT_FOUND")

	if got := e.scalar(`SELECT string_agg(action, ',' ORDER BY id) FROM audit_logs WHERE target_type IN ('bank_account', 'wallet')`); got !=
		"bank_account.created,bank_account.updated,bank_account.deactivated,wallet.created,wallet.updated,wallet.deactivated" {
		t.Errorf("BR-26: %s", got)
	}
	// Deactivating twice changes nothing and logs nothing.
	e.do("DELETE", base+"/wallets/"+w.Id.String(), boss.token, nil).want(http.StatusOK, "")
	if n := e.scalar("SELECT count(*) FROM audit_logs WHERE action IN ('wallet.deactivated', 'bank_account.deactivated')"); n != "2" {
		t.Errorf("%s deactivation entries", n)
	}
}

func TestEntities_UC05_Delete(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	ent := e.createEntity(boss, map[string]any{"legalName": "HKD", "ownerName": "A"})
	e.exec(`INSERT INTO stores (id, household_id, business_entity_id, name, color, store_type_code, store_type_version,
		allow_negative_stock, created_at, updated_at) VALUES (gen_random_uuid(), $1, $2, 'CH', 'red', 'fnb.bakery', 1, true, now(), now())`,
		boss.household, ent.Id)
	e.do("DELETE", e.entityPath(boss, "/"+ent.Id.String()), boss.token, nil).want(http.StatusConflict, "ENTITY_HAS_STORES")

	spare := e.createEntity(boss, map[string]any{"legalName": "HKD 2", "ownerName": "B"})
	e.do("POST", e.entityPath(boss, "/"+spare.Id.String()+"/bank-accounts"), boss.token,
		map[string]any{"bankName": "VCB", "accountNumber": "0123456789", "accountHolder": "B"}).want(http.StatusCreated, "")
	e.do("DELETE", e.entityPath(boss, "/"+spare.Id.String()), boss.token, nil).want(http.StatusNoContent, "")
	e.do("GET", e.entityPath(boss, "/"+spare.Id.String()), boss.token, nil).want(http.StatusNotFound, "ENTITY_NOT_FOUND")
	if got := e.scalar("SELECT concat((SELECT count(*) FROM audit_logs WHERE action = 'business_entity.deleted'), (SELECT count(*) FROM entity_bank_accounts WHERE business_entity_id = $1::uuid))", spare.Id); got != "10" {
		t.Errorf("deleted entries and leftover accounts = %s", got)
	}
}

func TestEntities_UC05_Permissions(t *testing.T) {
	e := newEnv(t)
	boss, manager, outsider := e.person(phone), e.person("0902222222"), e.person("0903333333")
	ent := e.createEntity(boss, map[string]any{"legalName": "HKD", "ownerName": "A"})
	store := e.addStore(boss.household, "CH", false)
	e.exec("INSERT INTO memberships (id, household_id, user_id, store_id, role, created_at) VALUES (gen_random_uuid(), $1, $2, $3, 'MANAGER', now())",
		boss.household, manager.id, store)
	id := "/" + ent.Id.String()
	calls := []struct {
		method, path string
		body         any
	}{
		{"GET", "", nil},
		{"POST", "", map[string]any{"legalName": "x", "ownerName": "x"}},
		{"GET", id, nil},
		{"PUT", id, map[string]any{"legalName": "x", "ownerName": "x", "taxCode": "0123456789"}},
		{"DELETE", id, nil},
		{"POST", id + "/bank-accounts", map[string]any{"bankName": "x", "accountNumber": "1234", "accountHolder": "x"}},
		{"POST", id + "/wallets", map[string]any{"provider": "x", "account": "x"}},
	}
	for _, c := range calls {
		// UC-05: a manager gets 403; so does someone from another household.
		e.do(c.method, e.entityPath(boss, c.path), manager.token, c.body).want(http.StatusForbidden, "FORBIDDEN")
		e.do(c.method, e.entityPath(boss, c.path), outsider.token, c.body).want(http.StatusForbidden, "FORBIDDEN")
	}
	// BR-01: through their own household, the outsider cannot reach it either.
	e.do("GET", e.entityPath(outsider, id), outsider.token, nil).want(http.StatusNotFound, "ENTITY_NOT_FOUND")
	e.do("PUT", e.entityPath(outsider, id), outsider.token, calls[3].body).want(http.StatusNotFound, "ENTITY_NOT_FOUND")
	e.do("DELETE", e.entityPath(outsider, id), outsider.token, nil).want(http.StatusNotFound, "ENTITY_NOT_FOUND")
	if got := e.scalar("SELECT concat(legal_name, ' ', coalesce(tax_code, '-')) FROM business_entities WHERE id = $1::uuid", ent.Id); got != "HKD -" {
		t.Errorf("entity changed: %s", got)
	}
}

func TestEntities_SuspendedHouseholdIsReadOnly(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	ent := e.createEntity(boss, map[string]any{"legalName": "HKD", "ownerName": "A"})
	e.exec("UPDATE households SET status = 'SUSPENDED'")
	e.do("GET", e.entityPath(boss, ""), boss.token, nil).want(http.StatusOK, "")
	e.do("POST", e.entityPath(boss, ""), boss.token, map[string]any{"legalName": "x", "ownerName": "x"}).want(http.StatusForbidden, "HOUSEHOLD_SUSPENDED")
	e.do("PUT", e.entityPath(boss, "/"+ent.Id.String()), boss.token, map[string]any{"legalName": "x", "ownerName": "x"}).
		want(http.StatusForbidden, "HOUSEHOLD_SUSPENDED")
	e.do("POST", e.entityPath(boss, "/"+ent.Id.String()+"/wallets"), boss.token, map[string]any{"provider": "x", "account": "x"}).
		want(http.StatusForbidden, "HOUSEHOLD_SUSPENDED")
}
