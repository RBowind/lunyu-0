package conversation_test

import (
	"errors"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // Ginkgo 测试 DSL 使用点导入
	. "github.com/onsi/gomega"    //nolint:revive // Ginkgo 测试 DSL 使用点导入

	"lunyu/internal/domain/conversation"
)

func councilCandidates() []conversation.SageProfile {
	profiles := make([]conversation.SageProfile, 0, 9)
	for index, group := range conversation.OriginalSeaGroups {
		profiles = append(profiles,
			conversation.SageProfile{
				ID: 100 + index*10, SeaGroup: group, CharacterType: conversation.CharacterTypeOriginal,
				SortOrder: (index + 1) * 10,
			},
			conversation.SageProfile{
				ID: 101 + index*10, SeaGroup: group, CharacterType: conversation.CharacterTypeOriginal,
				SortOrder: (index+1)*10 + 1,
			},
		)
	}
	profiles = append(profiles, conversation.SageProfile{
		ID: 1, SeaGroup: conversation.SeaGroupHuman, CharacterType: conversation.CharacterTypeHuman,
	})
	return profiles
}

var _ = Describe("八海编制", func() {
	It("从话题排序里选出八席，每片原创海各一位", func() {
		candidates := councilCandidates()
		ranked := []int{100, 101, 110, 111, 120, 121, 130, 131, 140, 141, 150, 151, 160, 161, 170, 171, 1}

		selected, err := conversation.SelectCouncil(candidates, ranked)

		Expect(err).NotTo(HaveOccurred())
		Expect(selected).To(HaveLen(conversation.CouncilSeats))
		Expect(selected).To(Equal([]int{100, 110, 120, 130, 140, 150, 160, 170}))
	})

	It("濠梁圣哲即使排在话题首位也不进群聊编制", func() {
		selected, err := conversation.SelectCouncil(councilCandidates(), []int{1, 100})

		Expect(err).NotTo(HaveOccurred())
		Expect(selected).NotTo(ContainElement(1))
		Expect(selected).To(HaveLen(conversation.CouncilSeats))
	})

	It("某海没有出现在话题排序里时，用该海 sort_order 最前的一位补位", func() {
		selected, err := conversation.SelectCouncil(councilCandidates(), []int{101, 111})

		Expect(err).NotTo(HaveOccurred())
		Expect(selected).To(Equal([]int{101, 111, 120, 130, 140, 150, 160, 170}))
	})

	It("候选不足八片原创海时返回匹配失败", func() {
		candidates := councilCandidates()[:14]

		selected, err := conversation.SelectCouncil(candidates, []int{100})

		Expect(errors.Is(err, conversation.ErrMatchEmpty)).To(BeTrue())
		Expect(selected).To(BeNil())
	})
})
