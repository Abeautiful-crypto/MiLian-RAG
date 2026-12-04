package service

import "strings"

// 用户"要求接入人工"的祈使表达：命中后跳过检索与生成，直接入人工队列。
var handoffRequestKeywords = []string{
	"转人工", "接人工", "转接人工", "转接客服", "转客服", "帮我转", "帮我接",
	"要人工", "找人工", "叫人工", "请人工", "换人工", "来人工", "喊人工",
	"人工客服", "人工服务", "人工坐席", "人工处理", "人工解答", "人工回复",
	"真人客服", "真人服务", "真人", "客服人员", "联系人工",
}

// 咨询类问句：问的是方式/电话/时间/流程，仍应由知识库回答，不能误转人工。
var handoffConsultKeywords = []string{
	"怎么", "如何", "怎样", "哪里", "哪儿", "在哪", "电话", "号码",
	"多少", "是什么", "什么方式", "渠道", "工作时间", "几点", "多久", "是否",
}

var handoffNormalizer = strings.NewReplacer(
	" ", "", "\u3000", "", "\t", "", "\n", "",
	"，", "", ",", "", "。", "", ".", "", "？", "", "?", "",
	"！", "", "!", "", "、", "", "：", "", ":", "", "；", "", ";", "",
	"～", "", "~", "", "「", "", "」", "", "《", "", "》", "",
)

// IsExplicitHandoff 判断用户是否在"要求接入人工客服"（而非咨询人工客服）。
//
// 判定顺序：先排除咨询类问句，再匹配要求类表达。这样
// "我转接到人工客服" → true（直接入队），
// "如何联系人工客服？" / "客服电话是多少" → false（仍走知识库）。
func IsExplicitHandoff(question string) bool {
	q := handoffNormalizer.Replace(strings.ToLower(strings.TrimSpace(question)))
	if q == "" {
		return false
	}
	for _, keyword := range handoffConsultKeywords {
		if strings.Contains(q, keyword) {
			return false
		}
	}
	for _, keyword := range handoffRequestKeywords {
		if strings.Contains(q, keyword) {
			return true
		}
	}
	return false
}
