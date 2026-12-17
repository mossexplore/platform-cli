package command

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/spf13/cobra"
)

const paginationRangeAnnotation = "ml-pagination-range"

func pagination(cmd *cobra.Command, defaultSize, maxSize int) (page, size *int) {
	flags := cmd.Flags()
	page = flags.Int("page", 1, "查询页码")
	size = flags.Int("page-size", defaultSize, "每页条数")
	_ = flags.SetAnnotation("page", paginationRangeAnnotation, []string{"[x>=1]"})
	_ = flags.SetAnnotation("page-size", paginationRangeAnnotation, []string{fmt.Sprintf("[1<=x<=%d]", maxSize)})
	return page, size
}

func validatePagination(page, size, maxSize int) error {
	if page < 1 || size < 1 || size > maxSize {
		return usageError{fmt.Errorf("page 或 page-size 超出有效范围，--page 必须大于等于 1，--page-size 必须为 1 到 %d", maxSize)}
	}
	return nil
}

func validPageTotal(raw json.RawMessage, page, pageSize, returned int) *int {
	var total *int
	if json.Unmarshal(raw, &total) != nil {
		return nil
	}
	return checkedPageTotal(total, page, pageSize, returned)
}

func checkedPageTotal(total *int, page, pageSize, returned int) *int {
	if total == nil || *total < 0 || page < 1 || pageSize < 1 {
		return nil
	}
	// The total must cover both this page's offset and the returned rows.
	if returned > 0 && (*total < returned || page-1 > (*total-returned)/pageSize) {
		return nil
	}
	return total
}

func writePageFooter(out io.Writer, page, size, returned int, total *int) error {
	if total != nil {
		_, err := fmt.Fprintf(out, "第 %d 页 · 每页 %d 条 · 共 %d 条\n", page, size, *total)
		return err
	}
	_, err := fmt.Fprintf(out, "第 %d 页 · 本页 %d 条\n", page, returned)
	return err
}
