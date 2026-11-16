package visual

import "testing"

func TestPortalGeometryContract(t *testing.T) {
	if HexWidth != 144 || HexHeight != 154 || HexGap != 8 || HexRowOverlap != 32 {
		t.Fatal("工作台六边形几何契约发生变化")
	}
	if PortalHeaderHeight != 76 || PortalBackground != (Color{0x0c, 0x1b, 0x32, 0xff}) {
		t.Fatal("工作台基础视觉契约发生变化")
	}
}
