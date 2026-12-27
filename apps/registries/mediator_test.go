package main

import (
	"context"
	"encoding/json"
	"testing"
)

// Another organization asks over X-Road, and the person it asked about sees
// which one it was: the one X-Road proved, not the one the request names.
func TestAnotherOrganizationAsksThroughTheMediator(t *testing.T) {
	w := newWorld(t)
	w.birth("Bat", "AA00000001", "")
	const clinic, query = "MN/GOV/1001/clinic", `{"query":{"content":{"Name":"Bat"}}}`
	w.do(200, "PUT", "/v1/databases/births/grants/anyone", `{"services":["data-read"]}`)
	w.Through(403, clinic, "POST", births+"/read", query, nil) // not even what is open to anyone
	w.do(204, "DELETE", "/v1/databases/births/grants/anyone", "")

	c, err := w.AddMember(context.Background(), "test", "The clinic", clinic, permData)
	if err != nil {
		t.Fatal(err)
	}
	w.Through(404, clinic, "POST", births+"/read", query, nil) // known, and given nothing
	w.do(200, "PUT", "/v1/databases/births/grants/client:"+c.ID, `{"services":["data-read"],"fields":["Name","Mother"],"masked":["Mother"]}`)
	o := w.read(w.Through(200, clinic, "POST", births+"/read", query, headers{headerReader: "BB00000009", headerName: "Officer Nine", headerBasis: "Case 7",
		headerMediator: "MN/GOV/9999/police", "Authorization": "Bearer " + w.key}))
	if o.str("content", "Mother") != "••••01" {
		t.Errorf("the clinic sees %v", o)
	}
	w.Through(403, clinic, "GET", births, "", nil)              // no lists
	w.Through(403, clinic, "GET", "/v1/databases", "", nil)     // nor the management
	w.Through(403, "MN/GOV/1001/other", "GET", births, "", nil) // nor another subsystem of the same organization

	var usage []object
	if err := json.Unmarshal(w.as(w.key, nil, 200, "GET", "/data/myPersonalDataUsage?userId=AA00000001&databaseId=births", "").Body.Bytes(), &usage); err != nil {
		t.Fatal(err)
	}
	if last := usage[0]; last.str("readerInstitutionId") != "MN/GOV/1001" || last.str(references, 0, "ReferenceID") != "Case 7" {
		t.Errorf("she sees %v", last)
	}
}
