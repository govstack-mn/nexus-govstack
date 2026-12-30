package main

import (
	"cmp"
	"context"

	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk/blockapi"
	"github.com/jackc/pgx/v5"
)

// An official who answers for what they approve signs it: a role of people can
// have a document to sign, like a turn of a party. It is approved when the
// phone has signed. What comes after knows who decided, and a role can be kept
// from whoever decided at another.

// official is who signs at the desk, and what the decision is to say.
type official struct {
	Number   string `json:"number"` // by which the phone is found
	UserName string `json:"userName"`
	Name     string `json:"name"`
	Note     string `json:"note"`
	By       who    `json:"by"`
}

func officialAbout(task string) string { return "official:" + task }

// officials are who decided at each role of people, or signs there now.
func (g *registration) officials(ctx context.Context, db querier, application string) (map[string]any, error) {
	rows, err := db.Query(ctx, `SELECT DISTINCT ON (t.role) t.role, t.assignee, t.operator FROM tasks t WHERE t.application_id = $1 AND NOT t.bot AND t.party = ''
		AND (t.state IN ('approved', 'rejected', 'sentBack') OR t.state = 'open' AND EXISTS (SELECT 1 FROM signings s WHERE s.task_id = t.id AND s.state IN ('asking', 'waiting')))
		ORDER BY t.role, t.created_at DESC`, application)
	if err != nil {
		return nil, err
	}
	out := map[string]any{}
	var role, id, name string
	_, err = pgx.ForEachRow(rows, []any{&role, &id, &name}, func() error {
		out[role] = map[string]any{"id": id, "name": name}
		return nil
	})
	return out, err
}

// free is whether somebody may change an open task: it is not being signed, and
// they did not decide at a role that this one is kept apart from.
func (g *registration) free(ctx context.Context, db querier, d *desk) error {
	if d.role.Sign != "" {
		s, err := signingOf(ctx, db, d.ID)
		if err != nil {
			return err
		}
		if s.going() {
			return conflict("SIGNING", "it is being signed on the phone")
		}
	}
	if len(d.role.Apart) == 0 || d.me.UserName == "" {
		return nil
	}
	var did bool
	if err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM tasks WHERE application_id = $1 AND role = ANY ($2) AND state IN ('approved', 'rejected', 'sentBack') AND lower(assignee) = lower($3))`,
		d.a.ID, d.role.Apart, d.me.UserName).Scan(&did); err != nil {
		return err
	}
	if did {
		return conflict("SAME_PERSON", "you decided on this application before: somebody else does this step")
	}
	return nil
}

// askOfficial has the phone of whoever approves show the paper. The decision is
// made when it is signed.
func (g *registration) askOfficial(r request, tx pgx.Tx, d *desk, note string) error {
	ctx := r.Context()
	set, err := g.settings(ctx, tx)
	if err != nil {
		return err
	}
	if set.Signature == nil {
		return conflict("NO_SIGNATURE", "nobody has set up the signatures yet")
	}
	if d.me.UserName == "" {
		return conflict("NOT_AN_OPERATOR", "an administrator signs nothing")
	}
	signer := map[string]any{}
	if r.By.Actor == ownDesk {
		claims, _ := ctx.Value(claimsKey{}).(map[string]any)
		for k, v := range claims {
			signer[k] = v
		}
	}
	signer["user_name"] = d.me.UserName
	o := official{UserName: d.me.UserName, Name: cmp.Or(d.name(), d.me.UserName), Note: note, By: r.By,
		Number: asText(formula(set.Signature.Person, scope{today: today(), values: map[string]any{"signer": signer}}))}
	if o.Number == "" {
		return conflict("NO_NUMBER", "the sign-in did not say by which number the phone is found")
	}
	if _, err := tx.Exec(ctx, `UPDATE tasks SET assignee = $2, operator = $3 WHERE id = $1`, d.ID, o.UserName, o.Name); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO signings (task_id, official) VALUES ($1, $2)`, d.ID, g.Seal(encode(o), officialAbout(d.ID))); err != nil {
		return err
	}
	if err := g.note(ctx, tx, r.By, &d.a.ID, d.a.service.Key, "asked to sign", map[string]any{"task": d.ID, "document": d.role.Sign}); err != nil {
		return err
	}
	return g.save(ctx, tx, d.a)
}

// officialOf is who signs, nil when it is a party.
func (g *registration) officialOf(ctx context.Context, db querier, signing, task string) (*official, error) {
	var sealed []byte
	if err := db.QueryRow(ctx, `SELECT official FROM signings WHERE id = $1`, signing).Scan(&sealed); err != nil || sealed == nil {
		return nil, err
	}
	var o official
	return &o, g.Unseal(sealed, officialAbout(task), &o)
}

// officialSigned is the decision that waited for the signature.
func (g *registration) officialSigned(ctx context.Context, tx pgx.Tx, a *application, t *task, role *Role, o *official) error {
	tag, err := tx.Exec(ctx, `UPDATE tasks SET state = 'approved', closed_at = now(), assignee = $2, operator = $3, note = $4 WHERE id = $1 AND state = 'open'`,
		t.ID, o.UserName, o.Name, g.Seal(encode(o.Note), "task:"+t.ID))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return conflict("OVER", "it was decided already")
	}
	if err := g.note(ctx, tx, o.By, &a.ID, a.service.Key, "role approved", map[string]any{"task": t.ID, "role": t.Role, "signed": role.Sign}); err != nil {
		return err
	}
	return g.decided(ctx, tx, a, role, approved, o.By)
}

// deskPaper is what an official is about to sign.
func (g *registration) deskPaper(r request) (any, error) {
	d, err := g.desk(r, g.DB(), false)
	if err != nil {
		return nil, err
	}
	if d.role.Sign == "" || d.State != "open" {
		return nil, missing("paper")
	}
	d.a.signer = map[string]any{d.Role: map[string]any{"id": d.me.UserName, "name": d.name()}}
	body, err := g.toSign(r.Context(), g.DB(), d.a, d.role)
	if err != nil {
		return nil, err
	}
	return blockapi.File("application/pdf", d.a.service.title(d.a.service.document(d.role.Sign).Name)+".pdf", body), nil
}

// signs checks what a role of people signs, and whom it is kept from.
func (c *checker) signs(r *Role) {
	if r.Sign != "" {
		if c.s.document(r.Sign) == nil {
			c.bad(r.ID, "it signs a document that the service does not have")
		}
		if c.s.template(r.Template) == nil {
			c.bad(r.ID, "there is no template %s", r.Template)
		}
		if r.Approved == nil {
			c.bad(r.ID, "it signs what it approves, and cannot approve")
		}
	}
	for _, id := range r.Apart {
		if o := c.s.role(id); o == nil || o.Kind != "human" || id == r.ID {
			c.bad(r.ID, "it is kept apart from %s, which is no other role of people", id)
		}
	}
}

// signedBefore is whether this role signed for the application already. Then
// something was sent back since, and it signs anew.
func (g *registration) signedBefore(ctx context.Context, db querier, a *application, role *Role) (did bool, err error) {
	if role.Kind == kindParty {
		return false, nil
	}
	err = db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM tasks WHERE application_id = $1 AND role = $2 AND state = 'approved')`, a.ID, role.ID).Scan(&did)
	return did, err
}
