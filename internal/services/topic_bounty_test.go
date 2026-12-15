package services

import (
	"strconv"
	"testing"

	"bbs-go/internal/models"
	"bbs-go/internal/models/constants"
	"github.com/mlogclub/simple/common/dates"
)

func TestTopicBountySettlement(t *testing.T) {
	for _, refundFirst := range []bool{false, true} {
		t.Run(map[bool]string{false: "reward", true: "refund"}[refundFirst], func(t *testing.T) {
			db := setupTopicCountTestDB(t)
			check := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			now := dates.NowTimestamp()
			owner, first, second := mustCreateUser(t, now), mustCreateUser(t, now), mustCreateUser(t, now)
			topic := mustCreateTopicWithStatus(t, owner.Id, constants.StatusOk)
			check(db.Model(topic).Updates(map[string]any{"type": constants.TopicTypeQA, "bounty_score": 5}).Error)
			check(db.Create(&models.UserScoreLog{UserId: owner.Id, SourceId: strconv.FormatInt(topic.Id, 10), SourceType: constants.SourceTypeQaBounty, Type: constants.ScoreTypeDecr, Score: -5}).Error)
			answer := func(uid int64) int64 {
				c := &models.Comment{UserId: uid, EntityType: constants.EntityTopic, EntityId: topic.Id, Content: "answer", ContentType: constants.ContentTypeText, Status: constants.StatusOk, CreateTime: now}
				check(db.Create(c).Error)
				return c.Id
			}
			a, b := answer(first.Id), answer(second.Id)
			if refundFirst {
				check(TopicService.Delete(topic.Id, owner.Id, nil))
				check(TopicService.Undelete(topic.Id))
			}
			for _, id := range []int64{a, a, b} {
				check(TopicService.AcceptAnswer(topic.Id, id, owner.Id, false))
			}
			check(db.First(topic, topic.Id).Error)
			if topic.AcceptedCommentId != b {
				t.Fatal("answer change lost")
			}
			check(TopicService.UnacceptAnswer(topic.Id, owner.Id, false))
			check(TopicService.Delete(topic.Id, owner.Id, nil))
			for _, user := range []*models.User{owner, first, second} {
				want := user.Score
				if (refundFirst && user == owner) || (!refundFirst && user == first) {
					want += 5
				}
				check(db.First(user, user.Id).Error)
				if user.Score != want {
					t.Fatalf("user %d score %d, want %d", user.Id, user.Score, want)
				}
			}
		})
	}
}
