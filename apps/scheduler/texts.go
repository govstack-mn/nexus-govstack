package main

import (
	"fmt"
	"strings"
	"time"
)

func pick(lang, mn, en string) string {
	if lang == "en" {
		return en
	}
	return mn
}

var weekdays = [2][7]string{{"ням", "даваа", "мягмар", "лхагва", "пүрэв", "баасан", "бямба"}, {"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"}}

func (g *block) when(lang string, from, to time.Time) string {
	from, to = from.In(g.zone), to.In(g.zone)
	day := weekdays[0][from.Weekday()]
	if lang == "en" {
		day = weekdays[1][from.Weekday()]
	}
	end := to.Format("15:04")
	if midnight(from) != midnight(to) {
		end = to.Format("2006.01.02 15:04")
	}
	return fmt.Sprintf("%s (%s) %s–%s", from.Format("2006.01.02"), day, from.Format("15:04"), end)
}

// words are the title and the body of a notice, with who sends it, what it is
// about and where to ask.
func (g *block) words(lang, kind string, a about, n entity) (title, body string) {
	say := func(mn, en string) string { return pick(lang, mn, en) }
	lines := []string{}
	add := func(mn, en, value string) {
		if value != "" {
			lines = append(lines, say(mn, en)+": "+value)
		}
	}
	office, address := n.Name, n.Address
	if lang == "en" {
		if n.NameEn != "" {
			office = n.NameEn
		}
		if n.AddrEn != "" {
			address = n.AddrEn
		}
	}
	first := ""
	switch kind {
	case "alert":
		title, first = n.Name+": "+a.Title, a.Body
	case "booked":
		title, first = say("Цаг захиалагдлаа", "Your appointment is booked"), say("Таны цаг баталгаажлаа.", "Your appointment is confirmed.")
	case "moved":
		title, first = say("Цаг өөрчлөгдлөө", "Your appointment was moved"), say("Таны цаг шинэ цаг руу шилжлээ.", "Your appointment has a new time.")
	case "reminder":
		title, first = say("Цагийн сануулга", "A reminder of your appointment"), say("Таны захиалсан цаг дөхлөө.", "Your appointment is soon.")
	case "cancelled":
		title, first = say("Цаг цуцлагдлаа", "Your appointment was cancelled"), say("Энэ цаг цуцлагдлаа.", "This appointment was cancelled.")
	case "appointment-cancelled":
		title, first = say("Нэг оролцогчийн цаг цуцлагдлаа", "A participant's appointment was cancelled"), say("Арга хэмжээ хэвээр үргэлжилнэ.", "The event itself goes on.")
	case "event-cancelled":
		if a.Code != "" {
			title, first = say("Захиалга цуцлагдлаа", "A booking was cancelled"), say("Энэ цаг дахин сул боллоо.", "The time is free again.")
			break
		}
		title, first = say("Арга хэмжээ цуцлагдлаа", "An event was cancelled"), say("Бүх оролцогчийн цаг цуцлагдлаа.", "Everybody's appointments were cancelled.")
	case "registered":
		title, first = say("Бүртгэгдлээ", "You were registered"), say("Та цагийн системд бүртгэгдлээ.", "You were registered in the scheduling system.")
	case "removed":
		title, first = say("Бүртгэлээс хасагдлаа", "You were removed"), say("Таны бүртгэл хаагдаж, цаашдын цагууд цуцлагдлаа.", "Your registration was closed and your appointments ahead were cancelled.")
	case "resource-removed":
		title, first = say("Нөөцийн бүртгэл хаагдлаа", "A resource was removed"), say("Энэ байгууллагад ажилладаг нөөцийн бүртгэл хаагдлаа.", "A resource that works for this entity was removed.")
	case "affiliation-removed":
		title, first = say("Харьяалал цуцлагдлаа", "An affiliation ended"), say("Нөөц энэ байгууллагад ажиллахаа болилоо.", "A resource no longer works for this entity.")
	case "alert-schedule-removed":
		title, first = say("Сануулга устгагдлаа", "A scheduled alert was removed"), say("Арга хэмжээний товлосон сануулга илгээгдэхгүй.", "An alert that was planned for the event will not be sent.")
	case "message-removed":
		title, first = say("Мессежийн загвар устгагдлаа", "A message was removed"), say("Үүнийг ашигласан илгээгдээгүй сануулгууд хамт устлаа.", "The alerts ahead that used it were removed with it.")
	}
	name := a.Name
	if lang == "en" && a.NameEn != "" {
		name = a.NameEn
	}
	add("Юу", "What", name)
	if !a.From.IsZero() {
		add("Хэзээ", "When", g.when(lang, a.From, a.To))
	}
	add("Хаана", "Where", strings.Trim(office+", "+address, ", "))
	add("Код", "Code", a.Code)
	add("Шалтгаан", "Why", a.Why)
	add("Дугаар", "ID", a.Subject)
	add("Лавлах", "Ask", strings.Trim(n.Phone+", "+n.Email, ", "))
	if a.Code != "" && (kind == "booked" || kind == "moved" || kind == "reminder") {
		lines = append(lines, "", say("Цагаа солих, цуцлах", "To move or cancel it")+": "+g.address+"/book#/mine")
	}
	if g.trial {
		lines = append(lines, "", say("Энэ бол туршилтын систем. Жинхэнэ цаг биш тул очих шаардлагагүй.", "This is a trial. The appointment is not real, so there is nowhere to go."))
	}
	return title, first + "\n\n" + strings.Join(lines, "\n")
}
