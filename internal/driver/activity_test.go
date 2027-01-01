package driver

import "testing"

func TestOwnSessions(t *testing.T) {
	const shop, blog = "shop:5432", "blog:5432"
	tests := []struct {
		name string
		do   func(o *Opened)
		// server and id name the session asked about.
		server, id string
		want       bool
	}{
		{name: "knows no session before one is opened", do: func(*Opened) {}, server: shop, id: "7"},
		{name: "knows a session that is open", do: func(o *Opened) { o.Add(shop, "7") }, server: shop, id: "7", want: true},
		{name: "tells a session from one of the same id on another server", do: func(o *Opened) { o.Add(shop, "7") }, server: blog, id: "7"},
		{
			name: "forgets a session once it is closed, as the server gives its id to another",
			do: func(o *Opened) {
				o.Add(shop, "7")
				o.Remove(shop, "7")
			},
			server: shop, id: "7",
		},
		{
			name: "keeps the other sessions of a server when one is closed",
			do: func(o *Opened) {
				o.Add(shop, "7")
				o.Add(shop, "8")
				o.Remove(shop, "7")
			},
			server: shop, id: "8", want: true,
		},
		{name: "takes the closing of a session it never knew", do: func(o *Opened) { o.Remove(shop, "7") }, server: shop, id: "7"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var o Opened
			tt.do(&o)
			if got := o.Has(tt.server, tt.id); got != tt.want {
				t.Errorf("got %v want %v", got, tt.want)
			}
		})
	}
}
