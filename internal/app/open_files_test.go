package app

import (
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

func TestOpenedFilesBeforeWindowAndStaleTimer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var o openedFiles
		o.add("甲.wav")
		time.Sleep(3 * openedTogether)
		if o.timer != nil {
			t.Fatal("timer polling before window creation")
		}
		groups := make(chan []string, 3)
		o.start(func(paths []string) { groups <- paths })
		old := o.generation
		time.Sleep(openedTogether / 2)
		o.add("乙.flac")
		o.flush(old)
		time.Sleep(openedTogether / 2)
		synctest.Wait()
		if len(groups) != 0 {
			t.Fatal("previous timer consumed the next batch")
		}
		time.Sleep(openedTogether)
		synctest.Wait()
		if len(groups) != 1 || !slices.Equal(<-groups, []string{"甲.wav", "乙.flac"}) {
			t.Fatal("expected one complete batch in input order")
		}
		o.add("取消.wav")
		o.stop()
		o.add("退出后.wav")
		time.Sleep(2 * openedTogether)
		synctest.Wait()
		if len(groups) != 0 || o.timer != nil || len(o.paths) != 0 {
			t.Fatal("delivered after quit")
		}
	})
}

func TestOpenedFilesDoNotOvertakeAnotherRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var o openedFiles
		release := make(chan struct{})
		var order []string
		o.start(func(paths []string) {
			if paths[0] == "slow" {
				<-release
			}
			order = append(order, paths...)
		})
		o.add("slow")
		time.Sleep(2 * openedTogether)
		o.add("next")
		time.Sleep(2 * openedTogether)
		synctest.Wait()
		if len(order) > 0 {
			t.Fatal(order)
		}
		close(release)
		synctest.Wait()
		time.Sleep(2 * openedTogether)
		synctest.Wait()
		if !slices.Equal(order, []string{"slow", "next"}) {
			t.Fatal(order)
		}
	})
}
