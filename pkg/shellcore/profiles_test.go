package shellcore

import "testing"

// 每台机器上都至少能开一种终端，默认的在最前，id 不重复，按 id 开的就是那一种。
func TestProfiles(t *testing.T) {
	list := Profiles()
	if len(list) == 0 {
		t.Fatal("一种终端都没找到")
	}
	if !list[0].Default {
		t.Error("默认的应该在最前")
	}
	ids := map[string]bool{}
	for _, p := range list {
		t.Logf("%s\t%s\t%s %v", p.ID, p.Name, p.Path, p.Args)
		if ids[p.ID] {
			t.Errorf("id %s 重复", p.ID)
		}
		ids[p.ID] = true
	}

	last := list[len(list)-1]
	spec, p, err := Shell("", last.ID)
	if err != nil || p.ID != last.ID || spec.Path != last.Path || spec.Dir == "" {
		t.Errorf("按 id 开：%v %v %v", spec, p, err)
	}
	if _, p, err := Shell("", ""); err != nil || !p.Default {
		t.Errorf("不指定时应开默认的：%v %v", p, err)
	}
	if _, _, err := Shell("", "no-such-shell"); err == nil {
		t.Error("没有的终端应该报错")
	}
}
