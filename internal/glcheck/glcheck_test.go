package glcheck_test

import (
	"runtime"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"QNibbler/internal/glcheck"
)

var _ = Describe("Checking OpenGL before the window opens", func() {
	DescribeTable("reads the version OpenGL reports",
		func(s string, major, minor int, ok bool) {
			ma, mi, good := glcheck.ParseVersion(s)
			Expect(good).To(Equal(ok))
			if ok {
				Expect([]int{ma, mi}).To(Equal([]int{major, minor}))
			}
		},
		Entry("Windows' own OpenGL (GDI Generic)", "1.1.0", 1, 1, true),
		Entry("Mesa software OpenGL", "4.5 (Compatibility Profile) Mesa 26.3.2", 4, 5, true),
		Entry("a graphics card driver", "4.6.0 NVIDIA 551.23", 4, 6, true),
		Entry("OpenGL ES", "OpenGL ES 3.2 Mesa 24.0", 3, 2, true),
		Entry("nothing", "", 0, 0, false),
		Entry("no number", "unknown", 0, 0, false),
	)

	It("needs 2.1 or newer, and does not stop QNibbler on a version it cannot read", func() {
		Expect(glcheck.Enough("1.1.0")).To(BeFalse())
		Expect(glcheck.Enough("2.0")).To(BeFalse())
		Expect(glcheck.Enough("2.1 Mesa")).To(BeTrue())
		Expect(glcheck.Enough("3.0")).To(BeTrue())
		Expect(glcheck.Enough("4.5 (Compatibility Profile) Mesa 26.3.2")).To(BeTrue())
		Expect(glcheck.Enough("unknown")).To(BeTrue())
	})

	It("says what was found, why, and the two ways out", func() {
		msg := glcheck.Message("1.1.0", "GDI Generic")
		Expect(msg).To(ContainSubstring("needs OpenGL 2.1"))
		Expect(msg).To(ContainSubstring("only OpenGL 1.1.0 (GDI Generic)"))
		Expect(msg).To(ContainSubstring("virtual desktop without 3D graphics"))
		Expect(msg).To(ContainSubstring("3D rendering"))
		Expect(msg).To(ContainSubstring("opengl32.dll and libgallium_wgl.dll"))
		Expect(msg).To(ContainSubstring("Virtual desktops without 3D graphics"), "the chapter of the manual")
		Expect(glcheck.Message("", "")).To(ContainSubstring("offers no OpenGL at all"))
	})

	It("does nothing on macOS and Linux", func() {
		if runtime.GOOS == "windows" {
			Skip("on Windows the check looks at the real OpenGL")
		}
		Expect(glcheck.Problem()).To(BeEmpty())
	})
})
