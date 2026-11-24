// Copyright (C) edocseal. 2024-present.
//
// Created at 2024-04-08, by liasica

package edocseal

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDownloadFile(t *testing.T) {
	t.Skip("样例文件含真实姓名与证件号，已替换为占位地址，启用前需在测试环境上传脱敏样例")

	path, sn, err := DownloadFile("https://cdn.example.com/test-user/contracts/test-contract.pdf", "templates")
	require.NoError(t, err)
	t.Log(sn)
	t.Log(path)
}
