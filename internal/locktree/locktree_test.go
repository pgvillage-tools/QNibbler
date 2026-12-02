package locktree

import (
	"os"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"QNibbler/internal/resultset"
)

// load reads psql -A output (header, rows separated by |, "(n rows)").
func load(name string) *resultset.Result {
	b, err := os.ReadFile("testdata/" + name)
	Expect(err).NotTo(HaveOccurred())
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	r := &resultset.Result{Columns: strings.Split(lines[0], "|")}
	for _, l := range lines[1:] {
		if strings.HasPrefix(l, "(") {
			continue
		}
		cells := strings.Split(l, "|")
		vals := make([]*string, len(r.Columns))
		for i := range vals {
			if i < len(cells) && cells[i] != "" {
				v := cells[i]
				vals[i] = &v
			}
		}
		r.AddRow(vals)
	}
	return r
}

var _ = Describe("A lock chain from a real server", func() {
	// holder 205 blocks 209 and 213; 213 also waits for 209; 217 waits for 213
	var tr *Tree
	BeforeEach(func() {
		var err error
		tr, err = Parse(load("chain.txt"))
		Expect(err).NotTo(HaveOccurred())
	})

	It("has one root cause: the holder", func() {
		Expect(tr.Roots).To(Equal([]int{205}))
	})

	It("counts the sessions the holder holds up", func() {
		Expect(tr.HeldUp(205)).To(Equal(3))
	})

	It("puts the longest wait first", func() {
		Expect(tr.Children[205]).To(HaveLen(2))
		Expect(tr.Children[205][0]).To(Equal(209))
		Expect(tr.Children[213]).To(Equal([]int{217}))
	})

	It("finds no deadlock", func() {
		Expect(tr.Deadlock).To(BeEmpty())
	})

	It("sums it up in one line", func() {
		Expect(tr.Summary()).To(HavePrefix("1 root cause · 3 sessions waiting · longest wait 4 s"))
	})

	It("labels the root and the waiters in plain words", func() {
		Expect(tr.Label(205, true)).To(And(ContainSubstring("holder"), ContainSubstring("blocks 3 sessions")))
		Expect(tr.Label(209, false)).To(ContainSubstring("a row that another transaction changed"))
		Expect(tr.Label(217, false)).To(ContainSubstring("read access to table lt"))
	})

	It("lists who blocks a session and how many it blocks", func() {
		Expect(tr.Detail(213)).To(And(ContainSubstring("Blocked by: pid 209, pid 205"), ContainSubstring("Blocks: 1 session")))
	})
})

var _ = Describe("A deadlock", func() {
	var tr *Tree
	var r *resultset.Result
	BeforeEach(func() {
		s := func(v string) *string { return &v }
		r = &resultset.Result{Columns: []string{"pid", "usename", "state", "query_secs", "query", "blocked_by", "waits_for"}}
		r.AddRow([]*string{s("10"), s("a"), s("active"), s("2"), s("update x"), s("{20}"), s("ShareLock on transactionid")})
		r.AddRow([]*string{s("20"), s("b"), s("active"), s("1"), s("update y"), s("{10}"), s("ShareLock on transactionid")})
		var err error
		tr, err = Parse(r)
		Expect(err).NotTo(HaveOccurred())
	})

	It("marks both sessions and still shows one of them as the root", func() {
		Expect(tr.Deadlock[10]).To(BeTrue())
		Expect(tr.Deadlock[20]).To(BeTrue())
		Expect(tr.Roots).To(Equal([]int{10}))
	})

	It("says so in the summary and the label", func() {
		Expect(tr.Summary()).To(ContainSubstring("deadlock"))
		Expect(tr.Label(20, false)).To(ContainSubstring("deadlock"))
	})

	It("says nobody waits when the result is empty", func() {
		empty, err := Parse(&resultset.Result{Columns: r.Columns})
		Expect(err).NotTo(HaveOccurred())
		Expect(empty.Summary()).To(Equal("No session is waiting for a lock"))
	})
})

var _ = DescribeTable("Locks in plain words",
	func(in, want string) { Expect(Lock(in)).To(Equal(want)) },
	Entry("a row changed by another transaction", "ShareLock on transactionid", "a row that another transaction changed"),
	Entry("LOCK TABLE", "AccessExclusiveLock on relation of public.lt", "sole access to table public.lt"),
	Entry("queued for a row", "ExclusiveLock on tuple of t", "its turn for a row of t (another session waits for it first)"),
	Entry("another table lock", "ShareUpdateExclusiveLock on relation of t", "a ShareUpdateExclusiveLock on table t"),
	Entry("something unknown stays as it is", "ShareLock on something", "ShareLock on something"),
	Entry("an advisory lock", "ExclusiveLock on advisory", "an advisory lock"),
)
