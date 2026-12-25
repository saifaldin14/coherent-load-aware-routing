package shadow

import "testing"

func TestExpiry(t *testing.T) {
	c := NewLRU(1000)
	c.Now, c.TTL = 10, 5
	c.Put(1, 10)
	if c.Now = 14; !c.Get(1) {
		t.Fatal("expired early")
	}
	if c.Now = 15; c.Has(1) {
		t.Fatal("not expired")
	}
	c.Write(1, 10, Update) // an expired copy is not updated
	if c.Has(1) || c.Get(1) {
		t.Fatal("update revived an expired copy")
	}
	c.Write(1, 10, Install)
	if !c.Get(1) {
		t.Fatal("install did not store")
	}
}
