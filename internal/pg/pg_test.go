package pg

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = DescribeTable("Cell text",
	func(oid uint32, in, want string) { Expect(cellText(oid, []byte(in))).To(Equal(want)) },
	Entry("true", uint32(oidBool), "t", "true"),
	Entry("false", uint32(oidBool), "f", "false"),
	Entry("a boolean array with NULL", uint32(oidBoolArray), "{t,f,NULL,t}", "{true,false,NULL,true}"),
	Entry("an empty boolean array", uint32(oidBoolArray), "{}", "{}"),
	Entry("text stays as it is", uint32(25), "t", "t"),
	Entry("an integer", uint32(23), "42", "42"),
	Entry("a text array is no boolean array", uint32(1009), "{f,t}", "{f,t}"),
)

var _ = Describe("The connection string", func() {
	p := Params{Host: "db", User: "rob", Password: `it's a "pw" \x`, Database: "app", SSLMode: "prefer"}

	It("quotes every value", func() {
		Expect(p.DSN()).To(Equal(`host='db' user='rob' password='it\'s a "pw" \\x' dbname='app' sslmode='prefer' application_name='QNibbler' connect_timeout='15'`))
	})

	It("hides the password when shown", func() {
		Expect(p.Redacted()).NotTo(Equal(p.DSN()))
		Expect(p.Redacted()).To(ContainSubstring("password=********"))
	})
})
