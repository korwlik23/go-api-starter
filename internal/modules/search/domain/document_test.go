package domain

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/require"
)

func TestDocumentsHoldOnlyTextVisitorsCanRead(t *testing.T) {
	t.Parallel()

	document := NewDocument(Translation{
		ID: "t", AccountID: "a", ContentID: "c", LocaleID: "l", Version: 4, Title: "บ้านโมเดิร์น", Excerpt: "",
		Question: "ราคาเท่าไร", Answer: "เริ่มต้น 2 ล้าน",
		Blocks: []byte(`[
			{"type":"callout","data":{"body":"ฟรีออกแบบ","heading":"โปรโมชั่น","internal_note":"hidden"}},
			{"type":"image","data":{"asset_id":"secretasset","src":"https://cdn.example/x","alt":"ห้องครัว"}},
			{"type":"comparison","data":{"rows":[{"label":"พื้นที่","values":["120 ตรม"]}]}},
			{"type":"steps","data":{"items":["นัดหมาย","เซ็นสัญญา"]}}]`),
	}, time.Unix(1, 0))

	require.Equal(t, "บ้านโมเดิร์น", document.TitleText)
	require.Equal(t, "โปรโมชั่น ฟรีออกแบบ ห้องครัว พื้นที่ 120 ตรม นัดหมาย เซ็นสัญญา ราคาเท่าไร เริ่มต้น 2 ล้าน", document.BodyText)
	require.Equal(t, "โปรโมชั่น ฟรีออกแบบ ห้องครัว พื้นที่ 120 ตรม นัดหมาย เซ็นสัญญา ราคาเท่าไร เริ่มต้น 2 ล้าน", document.Summary)
	require.Contains(t, document.Grams, "บ้")
	require.Contains(t, document.Grams, "ฟร")
	require.Equal(t, Stamp{Version: 4, Format: IndexFormat}, document.Stamp)
	for _, hidden := range []string{"hidden", "secretasset", "cdn"} {
		require.NotContains(t, document.BodyText, hidden)
	}
}

func TestDocumentsPreferTheExcerptAndStayBounded(t *testing.T) {
	t.Parallel()

	document := NewDocument(Translation{
		Title: "t", Excerpt: "  สรุป\n สั้น ๆ ", Blocks: []byte(`[{"type":"text","data":{"text":"` + strings.Repeat("ก ", 30_000) + `"}}]`),
	}, time.Unix(1, 0))
	require.Equal(t, "สรุป สั้น ๆ", document.Summary)
	require.LessOrEqual(t, utf8.RuneCountInString(document.BodyText), maximumBodyRunes)

	long := NewDocument(Translation{Title: "t", Blocks: []byte(`[{"type":"text","data":{"text":"` + strings.Repeat("ก", 900) + `"}}]`)}, time.Unix(1, 0))
	require.Equal(t, maximumSummaryRunes, utf8.RuneCountInString(long.Summary))
	require.True(t, strings.HasSuffix(long.Summary, "…"))

	require.Empty(t, NewDocument(Translation{Title: "t", Blocks: []byte(`{broken`)}, time.Unix(1, 0)).BodyText)
}
