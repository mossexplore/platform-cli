package command

import (
	"fmt"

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
