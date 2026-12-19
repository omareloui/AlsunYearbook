package main

import "testing"

func TestRewrite(t *testing.T) {
	in := `a{color:red}@scope (.s-x){.card{x:1}.card .head,button.n:hover::before{y:2}@media screen and (min-width:768px){.card>p{z:3}}@keyframes k{from{a:1}to{a:2}}}b{c:d}`
	want := `a{color:red}.s-x .card,.card.s-x{x:1}.s-x .card .head,.card.s-x .head,.s-x button.n:hover::before,button.n:hover.s-x::before{y:2}@media screen and (min-width:768px){.s-x .card>p,.card.s-x>p{z:3}}@keyframes k{from{a:1}to{a:2}}b{c:d}`
	got, err := Rewrite(in)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestNotPseudoArgs(t *testing.T) {
	got := onFirstCompound(`.a:not(.b .c) .d`, ".s")
	if got != `.a:not(.b .c).s .d` {
		t.Errorf("got %s", got)
	}
}
