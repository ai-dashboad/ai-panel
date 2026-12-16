package service

import (
	"testing"
	"time"
)

func TestKeyExpiresAtPersistedAndCleared(t *testing.T) {
	s := newKeySvc(t)
	exp := time.Now().UTC().Add(48 * time.Hour).Truncate(time.Second).Format(time.RFC3339)
	created := call(t, s.create, "POST", "/api/v1/keys", `{"name":"exp","expiresAt":"`+exp+`","allowedModels":["gpt-4o"]}`, nil)
	if created["_code"] != float64(200) {
		t.Fatalf("%v", created)
	}
	if created["expiresAt"] == nil {
		t.Fatalf("expiresAt not persisted: %v", created)
	}
	models, _ := created["allowedModels"].([]interface{})
	if len(models) != 1 || models[0] != "gpt-4o" {
		t.Fatalf("allowedModels %v", created["allowedModels"])
	}
	id := created["id"].(string)

	// regenerate keeps expiry + allow-list
	regen := call(t, s.regenerate, "POST", "/api/v1/keys/"+id+"/regenerate", "", map[string]string{"keyId": id})
	if regen["_code"] != float64(200) || regen["expiresAt"] == nil {
		t.Fatalf("regen lost expiresAt: %v", regen)
	}
	rm, _ := regen["allowedModels"].([]interface{})
	if len(rm) != 1 || rm[0] != "gpt-4o" {
		t.Fatalf("regen lost allow-list: %v", regen)
	}
	id2 := regen["id"].(string)

	// clear expiry with empty string
	cleared := call(t, s.update, "PUT", "/api/v1/keys/"+id2, `{"expiresAt":""}`, map[string]string{"keyId": id2})
	if cleared["_code"] != float64(200) || cleared["expiresAt"] != nil {
		t.Fatalf("clear failed: %v", cleared)
	}

	bad := call(t, s.create, "POST", "/api/v1/keys", `{"name":"bad","expiresAt":"not-a-date"}`, nil)
	if bad["_code"] == float64(200) {
		t.Fatalf("accepted bad expiresAt")
	}
}
