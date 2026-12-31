package main

import "testing"

func TestAChoiceUnderAnother(t *testing.T) {
	named := func(id, within string, options ...Option) *Element {
		return &Element{ID: id, Type: "select", Label: Text{"": id}, Within: within, Options: options}
	}
	levels := func() []*Element {
		return []*Element{
			named("province", "", Option{Value: "11", Label: Text{"mn": "Улаанбаатар", "en": "Ulaanbaatar"}}, Option{Value: "84", Label: Text{"": "Khovd"}}),
			named("district", "province", Option{Value: "1107", Label: Text{"mn": "Баянгол", "en": "Bayangol"}, Under: "11"}, Option{Value: "8401", Label: Text{"": "Jargalant"}, Under: "84"}),
			named("ward", "district", Option{Value: "110751", Label: Text{"": "1st"}, Under: "1107"}),
		}
	}
	s := example(t, func(s *Service) {
		s.Screens[1].Elements = append(s.Screens[1].Elements, levels()...)
		s.Screens[1].Elements = append(s.Screens[1].Elements, &Element{ID: "place", Type: "text", Label: Text{"": "Place"}, Formula: `CONCAT_WS(", ", LABEL(province), LABEL(district), LABEL(ward))`},
			&Element{ID: "homes", Type: typeTable, Label: Text{"": "Homes"}, Elements: levels()[:2]})
	})
	if faults := s.check(); len(faults) > 0 {
		t.Fatal(faults)
	}
	st := judged(s, values("province", "11", "district", "1107", "ward", "110751", "homes", []any{values("province", "84", "district", "8401"), values("province", "11", "district", "8401")}))
	if st.Values["place"] != "Ulaanbaatar, Bayangol, 1st" {
		t.Errorf("the place is %v", st.Values["place"])
	}
	if faultOf(st, "district") != "" || faultOf(st, "ward") != "" || faultOf(st, "homes.0.district") != "" || faultOf(st, "homes.1.district") != "CHOICE" {
		t.Errorf("%v", st.Faults)
	}
	// Another province leaves nothing of what was under the first.
	st = judged(s, values("province", "84", "district", "1107", "ward", "110751"))
	if st.Values["district"] != nil || st.Values["ward"] != nil || faultOf(st, "district") != "CHOICE" || st.Values["place"] != "Khovd" {
		t.Errorf("%v %v", st.Values, st.Faults)
	}
	// On paper it is in the paper's language.
	st = judged(s, values("province", "11", "district", "1107"))
	st.sc.lang = "mn"
	if got := filled("{LABEL(province)}: {LABEL(district)}", st.sc, nil); got != "Улаанбаатар: Баянгол" {
		t.Errorf("on paper %q", got)
	}
	for name, change := range map[string]func(*Service){
		"itself": func(s *Service) {
			s.Screens[1].Elements = append(s.Screens[1].Elements, named("a", "a", Option{Value: "1"}))
		},
		"a later": func(s *Service) { s.Screens[1].Elements = append(s.Screens[1].Elements, levels()[1], levels()[0]) },
		"of a text": func(s *Service) {
			s.Screens[1].Elements = append(s.Screens[1].Elements, named("a", "company_name", Option{Value: "1"}))
		},
	} {
		if faults := example(t, change).check(); len(faults) == 0 {
			t.Errorf("%s is let through", name)
		}
	}
	if _, err := parse(`LABEL("x")`); err == nil {
		t.Error("LABEL of a text is let through")
	}
}
