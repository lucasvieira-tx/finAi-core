package telegram

import "testing"

func TestNotifyGoesToOwner(t *testing.T) {
	c := &fakeClient{}
	d := NewDispatcher(owner, nil, quiet)
	d.SetClient(c)
	if err := d.Notify(t.Context(), Reply{Text: "oi"}); err != nil {
		t.Fatal(err)
	}
	if err := d.NotifyPhoto(t.Context(), Photo{Data: []byte("png"), MIME: "image/png"}); err != nil {
		t.Fatal(err)
	}
	out := c.all()
	if len(out) != 2 || out[0].ChatID != owner || out[0].Reply.Text != "oi" || out[1].Kind != "photo" || out[1].ChatID != owner {
		t.Errorf("%+v", out)
	}
}
