package main

import "testing"

func TestUnreadOrderAndCount(t *testing.T) {
	s := State{Items: []Article{{When: 10}, {When: 2}, {When: 5}, {When: 2}}}
	rows := []int{0, 1, 2, 3}
	s.oldestFirst(rows)
	for j, i := range []int{1, 3, 2, 0} {
		if rows[j] != i {
			t.Fatal(rows)
		}
	}
	old := mux
	defer func() { mux = old }()
	mux = false
	if unreadPacket(12) != "\033]7501;state=count:id=nnw-unread:app=nnw:count=12\033\\" {
		t.Fatal("raw")
	}
	mux = true
	if unreadPacket(0) != "\033Ptmux;\033\033]7501;state=count:id=nnw-unread:app=nnw:count=0\033\033\\\033\\" {
		t.Fatal("wrapped")
	}
}
