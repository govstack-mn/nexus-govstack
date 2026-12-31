/*
 * Gerege Nexus
 * Copyright (c) 2026 Gerege Systems Development Team, Gerege Nomadica Foundation
 * SPDX-License-Identifier: Apache-2.0
 */

package develop

import (
	"context"
	"slices"
	"time"
)

// Report is what was done in a period: the tasks begun or finished in it.
type Report struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Total Sums   `json:"total"`
	// By project and by person, the most work first.
	Projects []Line `json:"projects"`
	People   []Line `json:"people"`
	Tasks    []Task `json:"tasks"`
}

// Sums are the figures of a report.
type Sums struct {
	Begun     int `json:"begun"`
	Done      int `json:"done"`
	Cancelled int `json:"cancelled"`
	// Open are those begun in the period and still not finished.
	Open int `json:"open"`
	// Failures are the times the checks or a deployment sent a task back.
	Failures int `json:"failures"`
	// Minutes is the median from the beginning to the end of those done; null without any.
	Minutes *int `json:"minutes"`
	took    []int
}

// Line is one project's or one person's part.
type Line struct {
	Name string `json:"name"`
	Sums
}

func (s *Sums) add(t Task, from, to time.Time) {
	in := func(at time.Time) bool { return !at.Before(from) && at.Before(to) }
	if in(t.CreatedAt) {
		s.Begun++
		if t.FinishedAt == nil {
			s.Open++
		}
	}
	s.Failures += t.Failures
	if t.FinishedAt == nil || !in(*t.FinishedAt) {
		return
	}
	if t.Status == stateCancelled {
		s.Cancelled++
		return
	}
	s.Done++
	s.took = append(s.took, int(t.FinishedAt.Sub(t.CreatedAt).Round(time.Minute).Minutes()))
	slices.Sort(s.took)
	middle := s.took[len(s.took)/2]
	if len(s.took)%2 == 0 {
		middle = (middle + s.took[len(s.took)/2-1]) / 2
	}
	s.Minutes = &middle
}

const dayFormat = "2006-01-02"

// zone is where a day begins and ends for the people here.
var zone = time.FixedZone("Asia/Ulaanbaatar", 8*60*60)

// days reads a period of whole days, both included; without them the last thirty.
func days(from, to string, now time.Time) (time.Time, time.Time, error) {
	today := now.In(zone)
	end := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, zone)
	var err error
	if to != "" {
		if end, err = time.ParseInLocation(dayFormat, to, zone); err != nil {
			return end, end, refusal("a day is written as 2026-12-31")
		}
	}
	begin := end.AddDate(0, 0, -29)
	if from != "" {
		if begin, err = time.ParseInLocation(dayFormat, from, zone); err != nil {
			return begin, end, refusal("a day is written as 2026-12-31")
		}
	}
	if end.Before(begin) || end.Sub(begin) > 366*24*time.Hour {
		return begin, end, refusal("a report is of one day to one year")
	}
	return begin, end.AddDate(0, 0, 1), nil
}

func (d *Develop) report(ctx context.Context, from, to, project string) (Report, error) {
	begin, end, err := days(from, to, time.Now())
	if err != nil {
		return Report{}, err
	}
	tasks, err := d.tasks(ctx, `WHERE ($3 = '' OR t.project = $3) AND ((t.created_at >= $1 AND t.created_at < $2) OR (t.finished_at >= $1 AND t.finished_at < $2))
		ORDER BY t.number DESC`, begin, end, project)
	if err != nil {
		return Report{}, err
	}
	out := Report{From: begin.Format(dayFormat), To: end.AddDate(0, 0, -1).Format(dayFormat), Projects: []Line{}, People: []Line{}, Tasks: tasks}
	add := func(lines *[]Line, name string, t Task) {
		at := slices.IndexFunc(*lines, func(l Line) bool { return l.Name == name })
		if at < 0 {
			at = len(*lines)
			*lines = append(*lines, Line{Name: name})
		}
		(*lines)[at].add(t, begin, end)
	}
	for _, t := range tasks {
		out.Total.add(t, begin, end)
		add(&out.Projects, t.System, t)
		add(&out.People, t.Person, t)
	}
	for _, lines := range [][]Line{out.Projects, out.People} {
		slices.SortStableFunc(lines, func(a, b Line) int { return b.Done - a.Done })
	}
	return out, nil
}
