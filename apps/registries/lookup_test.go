package main

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

const peopleJSON = `{"code":"people","name":"People","schema":{"type":"object","required":["Number","Name"],"properties":{
	"Number":{"type":"string","primaryKey":true,"personalData":true,"personalDataId":true},
	"Register":{"type":"string","secret":true,"unique":true,"personalData":true},
	"Name":{"type":"string","personalData":true},"Born":{"type":"string","format":"date","personalData":true}}}}`

func (w *world) registry(body string, more ...string) {
	w.t.Helper()
	code := strings.SplitN(strings.SplitN(body, `"code":"`, 2)[1], `"`, 2)[0]
	w.do(201, "POST", "/v1/databases", body)
	if strings.Contains(body, `"secret":true`) {
		w.do(200, "PUT", "/v1/databases/"+code+"/key", `{}`)
	}
	w.do(200, "POST", "/v1/databases/"+code+"/publish", `{}`)
	for _, content := range more {
		w.do(200, "POST", "/data/"+code+"/latest/create", `{"write":{"content":`+content+`}}`)
	}
}

func onTerms(perDay int, more string) string {
	return fmt.Sprintf(`{"services":["data-lookup"],"fields":["Number","Name"],"purpose":"The law on it, article 5","until":%q,"perDay":%d%s}`, time.Now().Add(time.Hour).UTC().Format(time.RFC3339), perDay, more)
}

func TestASystemAsksByANumberOnItsTerms(t *testing.T) {
	w := newWorld(t)
	w.registry(peopleJSON, `{"Number":"100000000001","Register":"АБ12345678","Name":"Bat","Born":"1990-01-02"}`, `{"Number":"100000000002","Name":"Bold"}`)
	c, key := w.Key(permData)
	grant := "/v1/databases/people/grants/client:" + c.ID
	for name, body := range map[string]string{"no terms": `{"services":["data-lookup"]}`, "no end": `{"services":["data-lookup"],"purpose":"x","perDay":5}`,
		"over": `{"services":["data-lookup"],"purpose":"x","perDay":5,"until":"2020-01-01T00:00:00Z"}`, "none a day": strings.Replace(onTerms(5, ""), `"perDay":5`, `"perDay":0`, 1)} {
		if o := w.do(400, "PUT", grant, body); o.str("code") == "" {
			t.Errorf("%s: %v", name, o)
		}
	}
	w.do(400, "PUT", "/v1/databases/people/grants/people", onTerms(5, ""))
	w.do(200, "PUT", grant, onTerms(5, ""))

	const at = "/data/people/latest/lookup"
	who := headers{headerReader: "clerk-7", headerBasis: "case 12"}
	ask := func(status int, more headers, number string) object {
		t.Helper()
		return w.read(w.as(key, more, status, "POST", at, fmt.Sprintf(`{"number":%q}`, number)))
	}
	ask(400, nil, "100000000001")
	ask(400, headers{headerReader: "clerk-7"}, "100000000001")
	ask(400, who, "  ")
	// By the secret number too, in small letters: and what is shown is only what was granted.
	for _, number := range []string{"100000000001", "АБ12345678", " аб12345678 "} {
		o := ask(200, who, number)
		if o.str("content", "Name") != "Bat" || o.get("content", "Register") != nil || o.get("content", "Born") != nil {
			t.Errorf("%s found %v", number, o)
		}
	}
	// Neither by a part, a name, nor any other service.
	ask(404, who, "10000000000")
	ask(404, who, "Bat")
	if o := ask(429, who, "100000000002"); o.str("code") != "DAY_IS_OVER" {
		t.Errorf("the sixth of five was %v", o)
	}
	w.as(key, who, 403, "GET", "/data/people/latest", "")
	w.as(key, who, 403, "POST", "/data/people/latest/read", `{"query":{"content":{"Number":"100000000001"}}}`)

	if n := w.count(`SELECT count(*) FROM log WHERE service = 'data-lookup' AND action = 'read' AND basis = 'case 12' AND reader_print IS NOT NULL AND record_id IS NOT NULL`); n != 3 {
		t.Errorf("%d of 3 are in the log with their reason", n)
	}
	if o := w.do(200, "GET", "/v1/databases/people/grants", ""); !strings.Contains(fmt.Sprint(o), "today:5") {
		t.Errorf("the use of the day is not shown: %v", o)
	}
	// The end comes by itself.
	if _, err := w.DB().Exec(t.Context(), `UPDATE grants SET until = now() - interval '1 second', per_day = 100 WHERE subject = $1`, "client:"+c.ID); err != nil {
		t.Fatal(err)
	}
	if o := ask(403, who, "100000000001"); o.str("code") != "FORBIDDEN" {
		t.Errorf("after its end: %v", o)
	}
	// Nor does it come without terms by everything at once, or by a role.
	w.do(200, "PUT", "/v1/roles/askers", `{"name":"Askers","services":["data-lookup"]}`)
	for _, body := range []string{`{"services":["*"]}`, `{"role":"askers"}`} {
		w.do(200, "PUT", grant, body)
		if o := ask(403, who, "100000000001"); o.str("code") != "TERMS" {
			t.Errorf("%s: %v", body, o)
		}
	}
	w.do(400, "POST", "/data/people/latest/read", `{"number":"1","query":{"content":{"Name":"Bat"}}}`)
}

func TestALookUpWithAConsent(t *testing.T) {
	w := newWorld(t)
	w.registry(peopleJSON, `{"Number":"100000000001","Name":"Bat"}`, `{"Number":"100000000002","Name":"Bold"}`)
	c, key := w.Key(permData)
	w.do(200, "PUT", "/v1/databases/people/grants/client:"+c.ID, onTerms(9, `,"consent":"7"`))
	const his = "10000000-0000-0000-0000-000000000001"
	w.agree(his, "7 100000000001")
	who := headers{headerReader: "clerk-7", headerBasis: "case 12", headerConsent: his, headerPersonAbout: "100000000001"}
	w.as(key, who, 200, "POST", "/data/people/latest/lookup", `{"number":"100000000001"}`)
	w.as(key, who, 404, "POST", "/data/people/latest/lookup", `{"number":"100000000002"}`) // his consent is for himself
	delete(who, headerConsent)
	w.as(key, who, 403, "POST", "/data/people/latest/lookup", `{"number":"100000000001"}`)
}

const unitsJSON = `{"code":"units","name":"Units","classification":"open","schema":{"type":"object","required":["Code","Name","Full"],"properties":{
	"Code":{"type":"string","primaryKey":true},"Name":{"type":"string"},"Full":{"type":"string"},
	"Parent":{"type":"string","link":{"database":"units","field":"Code"}}}}}`

const homesJSON = `{"code":"homes","name":"Homes","schema":{"type":"object","required":["Province","District"],"properties":{
	"No":{"type":"string","primaryKey":true},
	"Province":{"type":"string","link":{"database":"units","field":"Code","label":"Name","parent":"Parent"}},
	"District":{"type":"string","link":{"database":"units","field":"Code","label":"Name","parent":"Parent","within":"Province","fill":{"Place":"Full"}}},
	"Place":{"type":"string","readOnly":true},"Street":{"type":"string"},
	"Address":{"type":"string","triggers":[{"actions":[{"type":"set-value","value":"{Place}"}]},
		{"conditions":[{"field":"Street","logic":"!=","value":""}],"actions":[{"type":"set-value","value":"{Place}, {Street}"}]}]}}}}`

func TestAPlaceIsChosenByItsLevels(t *testing.T) {
	w := newWorld(t)
	w.registry(unitsJSON, `{"Code":"11","Name":"Ulaanbaatar","Full":"Ulaanbaatar"}`, `{"Code":"84","Name":"Khovd","Full":"Khovd"}`,
		`{"Code":"1107","Name":"Bayangol","Full":"Ulaanbaatar, Bayangol","Parent":"11"}`, `{"Code":"8401","Name":"Jargalant","Full":"Khovd, Jargalant","Parent":"84"}`)
	w.registry(homesJSON)
	write := func(status int, method, path, body string) object {
		t.Helper()
		return w.do(status, method, "/data/homes/latest/"+path, body)
	}
	o := write(200, "POST", "create", `{"write":{"content":{"No":"1","Province":"11","District":"1107","Street":"Peace 1"}}}`)
	if o.str("content", "Place") != "Ulaanbaatar, Bayangol" || o.str("content", "Address") != "Ulaanbaatar, Bayangol, Peace 1" {
		t.Errorf("written %v", o)
	}
	for name, content := range map[string]string{"another's": `"Province":"84","District":"1107"`, "a district for a province": `"Province":"1107","District":"1107"`,
		"none": `"Province":"99","District":"1107"`, "by hand": `"Province":"11","District":"1107","Place":"Paris"`} {
		if o := write(400, "POST", "create", `{"write":{"content":{"No":"2",`+content+`}}}`); o.str("code") == "" {
			t.Errorf("%s: %v", name, o)
		}
	}
	// The one above cannot go from under the one below.
	write(400, "PUT", "update", `{"query":{"content":{"No":"1"}},"write":{"content":{"Province":"84"}}}`)
	if o := write(200, "PUT", "update", `{"query":{"content":{"No":"1"}},"write":{"content":{"Province":"84","District":"8401"}}}`); o.str("content", "Place") != "" && o.str("content", "Place") != "Khovd, Jargalant" {
		t.Errorf("changed %v", o)
	}
	if o := w.do(200, "GET", "/data/homes/latest?query.District=8401", ""); o.str("results", 0, "Address") != "Khovd, Jargalant, Peace 1" {
		t.Errorf("by the district: %v", o)
	}
	if o := w.do(200, "GET", "/data/units/latest?empty=Parent&orderBy=Code", ""); o.len("results") != 2 {
		t.Errorf("the top: %v", o)
	}
	for name, change := range map[string][2]string{"no parent": {`"parent":"Parent","within":"Province"`, `"within":"Province"`}, "within what": {`"within":"Province"`, `"within":"Street"`},
		"fill what": {`"Place":"Full"`, `"Street":"Full"`}} {
		if o := w.do(400, "POST", "/v1/databases", strings.Replace(strings.Replace(homesJSON, change[0], change[1], 1), `"homes"`, `"homes2"`, 1)); o.str("code") == "" {
			t.Errorf("%s: %v", name, o)
		}
	}
	w.do(201, "POST", "/v1/databases", strings.Replace(strings.Replace(homesJSON, `"Place":"Full"`, `"Place":"Fool"`, 1), `"homes"`, `"homes2"`, 1))
	w.do(409, "POST", "/v1/databases/homes2/publish", `{}`)
}

// What a system cannot read there, it does not get by copying it from there.
func TestALinkDoesNotCopyWhatIsNotReadable(t *testing.T) {
	w := newWorld(t)
	w.registry(peopleJSON, `{"Number":"100000000001","Name":"Bat"}`)
	c, key := w.Key(permData, permManage)
	w.do(200, "PUT", "/v1/databases/people/grants/client:"+c.ID, `{"services":["data-exists"],"fields":["Number","Name"]}`)
	body := func(code, link string) string {
		return `{"code":"` + code + `","name":"Theirs","schema":{"type":"object","properties":{"Who":{"type":"string","link":{"database":"people","field":"Number"` + link + `}},"Name":{"type":"string","readOnly":true}}}}`
	}
	for code, link := range map[string]string{"plain": ``, "copies": `,"fill":{"Name":"Name"}`, "shows": `,"label":"Name"`} {
		w.as(key, nil, 201, "POST", "/v1/databases", body(code, link))
		w.as(key, nil, map[bool]int{true: 200, false: 409}[link == ""], "POST", "/v1/databases/"+code+"/publish", `{}`)
	}
	w.do(200, "PUT", "/v1/databases/people/grants/client:"+c.ID, `{"services":["data-exists","data-read"],"fields":["Number","Name"]}`)
	w.as(key, nil, 200, "POST", "/v1/databases/copies/publish", `{}`)
}
