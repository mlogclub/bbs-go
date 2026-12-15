package services

import (
	"bbs-go/internal/models/constants"
	"bbs-go/internal/models/req"
	"bbs-go/internal/pkg/event"
	"bbs-go/internal/pkg/locales"
	"bbs-go/internal/pkg/search"
	"errors"
	"math"
	"net/http"
	"strconv"

	"bbs-go/internal/pkg/params"

	"github.com/mlogclub/simple/common/dates"
	"github.com/mlogclub/simple/common/strs"
	"github.com/mlogclub/simple/sqls"

	"gorm.io/gorm"

	"bbs-go/internal/cache"
	"bbs-go/internal/models"
	"bbs-go/internal/repositories"
)

var TopicService = newTopicService()

func newTopicService() *topicService {
	return &topicService{}
}

type topicService struct{}

func (s *topicService) Get(id int64) *models.Topic {
	return repositories.TopicRepository.Get(sqls.DB(), id)
}

func (s *topicService) Take(where ...interface{}) *models.Topic {
	return repositories.TopicRepository.Take(sqls.DB(), where...)
}

func (s *topicService) Find(cnd *sqls.Cnd) []models.Topic {
	return repositories.TopicRepository.Find(sqls.DB(), cnd)
}

func (s *topicService) FindOne(cnd *sqls.Cnd) *models.Topic {
	return repositories.TopicRepository.FindOne(sqls.DB(), cnd)
}

func (s *topicService) FindPageByParams(params *params.QueryParams) (list []models.Topic, paging *sqls.Paging) {
	return repositories.TopicRepository.FindPageByParams(sqls.DB(), params)
}

func (s *topicService) FindPageByCnd(cnd *sqls.Cnd) (list []models.Topic, paging *sqls.Paging) {
	return repositories.TopicRepository.FindPageByCnd(sqls.DB(), cnd)
}

func (s *topicService) Count(cnd *sqls.Cnd) int64 {
	return repositories.TopicRepository.Count(sqls.DB(), cnd)
}

func (s *topicService) Updates(id int64, columns map[string]interface{}) error {
	if err := repositories.TopicRepository.Updates(sqls.DB(), id, columns); err != nil {
		return err
	}

	// 添加索引
	search.UpdateTopicIndex(s.Get(id))

	return nil
}

func (s *topicService) UpdateColumn(id int64, name string, value interface{}) error {
	if err := repositories.TopicRepository.UpdateColumn(sqls.DB(), id, name, value); err != nil {
		return err
	}

	// 添加索引
	search.UpdateTopicIndex(s.Get(id))

	return nil
}

// settleBounty 必须在同一事务更新帖子行后调用，使并发发奖和退款按帖子串行。
// 只检查入账流水，排除发帖时的扣款，并兼容升级前已结算的悬赏。
func settleBounty(ctx *sqls.TxContext, topic *models.Topic, recipient int64, source, description string) (int, error) {
	id := strconv.FormatInt(topic.Id, 10)
	var count int64
	if err := ctx.Tx.Model(&models.UserScoreLog{}).
		Where("source_id = ? AND source_type IN ? AND type = ?", id,
			[]string{constants.SourceTypeQaBounty, constants.SourceTypeQaBountyRefund}, constants.ScoreTypeIncr).
		Count(&count).Error; err != nil || count > 0 {
		return 0, err
	}
	if err := UserService.AddScoreTx(ctx, recipient, topic.BountyScore, source, id, description); err != nil {
		return 0, err
	}
	return topic.BountyScore, nil
}

// Delete 删除
func (s *topicService) Delete(topicId, deleteUserId int64, r *http.Request) error {
	topic := s.Get(topicId)
	if topic == nil {
		return nil
	}
	err := sqls.WithTransaction(func(ctx *sqls.TxContext) error {
		result := ctx.Tx.Model(&models.Topic{}).Where("id = ? AND status <> ?", topicId, constants.StatusDeleted).
			UpdateColumn("status", constants.StatusDeleted)
		if result.Error != nil || result.RowsAffected == 0 {
			return result.Error
		}
		if topic.Type == constants.TopicTypeQA && topic.BountyScore > 0 {
			if _, err := settleBounty(ctx, topic, topic.UserId, constants.SourceTypeQaBountyRefund, locales.Get("topic.bounty_refund")); err != nil {
				return err
			}
		}
		// 话题标签软删除
		if err := TopicTagService.DeleteByTopicId(ctx, topicId); err != nil {
			return err
		}
		// 附件软删除（同一事务内执行，避免 SQLite 卡住）
		if err := AttachmentService.SoftDeleteByTopicId(ctx, topicId); err != nil {
			return err
		}
		// 用户发帖计数 -1（仅当帖子此前处于已发布状态才计入过数量）
		if topic.Status == constants.StatusOk {
			if err := UserService.DecrTopicCount(ctx, topic.UserId); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	search.DeleteTopicIndex(topicId)
	event.Send(event.TopicDeleteEvent{
		UserId:       topic.UserId,
		TopicId:      topic.Id,
		DeleteUserId: deleteUserId,
	})
	return nil
}

// Undelete 取消删除
func (s *topicService) Undelete(id int64) error {
	topic := s.Get(id)
	if topic == nil {
		return nil
	}
	err := sqls.WithTransaction(func(ctx *sqls.TxContext) error {
		if err := repositories.TopicRepository.UpdateColumn(ctx.Tx, id, "status", constants.StatusOk); err != nil {
			return err
		}
		if err := TopicTagService.UndeleteByTopicId(ctx, id); err != nil {
			return err
		}
		// 用户发帖计数 +1（此前非已发布状态未计入，进入已发布后计入）
		if topic.Status != constants.StatusOk {
			if err := UserService.IncrTopicCount(ctx, topic.UserId); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil {
		search.UpdateTopicIndex(s.Get(id))
	}
	return err
}

// Audit 审核通过，将待审核（或已删除）的话题置为已发布，并同步用户发帖计数
func (s *topicService) Audit(id int64) error {
	topic := s.Get(id)
	if topic == nil {
		return errors.New(locales.Get("common.not_found"))
	}
	if topic.Status == constants.StatusOk {
		return nil
	}
	err := sqls.WithTransaction(func(ctx *sqls.TxContext) error {
		if err := repositories.TopicRepository.UpdateColumn(ctx.Tx, id, "status", constants.StatusOk); err != nil {
			return err
		}
		// 用户发帖计数 +1（此前为待审核/已删除状态，未计入发帖数）
		if err := UserService.IncrTopicCount(ctx, topic.UserId); err != nil {
			return err
		}
		return nil
	})
	if err == nil {
		search.UpdateTopicIndex(s.Get(id))
	}
	return err
}

// 更新
func (s *topicService) Edit(userId, topicId int64, form req.EditTopicReq) error {
	if len(form.Title) == 0 {
		return errors.New(locales.Get("topic.title_required"))
	}

	if strs.RuneLen(form.Title) > 128 {
		return errors.New(locales.Get("topic.title_too_long"))
	}

	category := repositories.CategoryRepository.Get(sqls.DB(), form.CategoryId)
	if category == nil || category.Status != constants.StatusOk {
		return errors.New(locales.Get("topic.category_not_found"))
	}
	topic := repositories.TopicRepository.Get(sqls.DB(), topicId)
	if topic == nil {
		return errors.New(locales.Get("common.not_found"))
	}
	// 编辑时附件数量校验（仅帖子类型）
	if topic.Type == constants.TopicTypeTopic && form.AttachmentIds != nil {
		attCfg := SysConfigService.GetAttachmentConfig()
		if !attCfg.Enabled {
			return errors.New(locales.Get("attachment.disabled"))
		}
		if len(form.AttachmentIds) > attCfg.MaxCount {
			return errors.New(locales.Getf("attachment.too_many", attCfg.MaxCount))
		}
	}
	if !category.Type.Supports(topic.Type) {
		return errors.New(locales.Get("topic.category_type_mismatch"))
	}

	hideContent := form.HideContent
	if topic.Type == constants.TopicTypeQA {
		// QA 话题忽略隐藏内容变更。
		hideContent = topic.HideContent
	}

	err := sqls.WithTransaction(func(ctx *sqls.TxContext) error {
		var (
			tagIds []int64
			err    error
		)
		if err = repositories.TopicRepository.Updates(ctx.Tx, topicId, map[string]interface{}{
			"category_id":  form.CategoryId,
			"title":        form.Title,
			"content":      form.Content,
			"hide_content": hideContent,
		}); err != nil {
			return err
		}

		// 创建帖子对应标签
		if tagIds, err = repositories.TagRepository.GetOrCreates(ctx.Tx, form.Tags); err != nil {
			return err
		}

		// 先删掉所有的标签
		if err := TopicTagService.HardDeleteTopicTags(ctx, topicId); err != nil {
			return err
		}
		// 然后重新添加标签
		if err := repositories.TopicTagRepository.AddTopicTags(ctx.Tx, topicId, tagIds); err != nil {
			return err
		}

		// 附件全量替换（仅当请求中带 attachmentIds 时，同一事务内执行避免 SQLite 卡住）
		if form.AttachmentIds != nil {
			if err := AttachmentService.ReplaceTopicAttachments(ctx, topicId, userId, form.AttachmentIds); err != nil {
				return err
			}
		}
		return nil
	})

	// 添加索引
	search.UpdateTopicIndex(s.Get(topicId))

	event.Send(event.TopicUpdateEvent{
		UserId:  userId,
		TopicId: topicId,
	})

	return err
}

// 推荐
func (s *topicService) SetRecommend(topicId int64, recommend bool) error {
	topic := s.Get(topicId)
	if topic == nil || topic.Status != constants.StatusOk {
		return errors.New(locales.Get("topic.topic_not_found"))
	}
	if topic.Recommend == recommend { // 推荐状态没变更
		return nil
	}
	if recommend {
		if err := s.Updates(topicId, map[string]interface{}{
			"recommend":      recommend,
			"recommend_time": dates.NowTimestamp(),
		}); err != nil {
			return err
		}
	} else {
		if err := s.UpdateColumn(topicId, "recommend", recommend); err != nil {
			return err
		}
	}

	// 发送事件
	event.Send(event.TopicRecommendEvent{
		TopicId:   topicId,
		Recommend: recommend,
	})

	// 添加索引
	search.UpdateTopicIndex(s.Get(topicId))

	return nil
}

// GetTopicTags 话题的标签
func (s *topicService) GetTopicTags(topicId int64) []models.Tag {
	topicTags := repositories.TopicTagRepository.Find(sqls.DB(), sqls.NewCnd().Where("topic_id = ?", topicId))

	var tagIds []int64
	for _, topicTag := range topicTags {
		tagIds = append(tagIds, topicTag.TagId)
	}
	return cache.TagCache.GetList(tagIds)
}

// GetTopics 帖子列表（最新、推荐、关注、节点）
func (s *topicService) GetTopics(user *models.User, categoryId, cursor int64, qaStatus, sort string) (topics []models.Topic, nextCursor int64, hasMore bool) {
	limit := constants.TopicListPageSize
	if categoryId == constants.CategoryIdFollow {
		if user != nil {
			return s._GetFollowTopics(user.Id, cursor)
		}
		return
	} else {
		return s._GetCategoryTopics(categoryId, cursor, limit, qaStatus, sort)
	}
}

// _GetCategoryTopics 帖子列表（最新、推荐、节点）
func (s *topicService) _GetCategoryTopics(categoryId, cursor int64, limit int, qaStatus, sort string) (topics []models.Topic, nextCursor int64, hasMore bool) {
	cnd := sqls.NewCnd()
	if categoryId > 0 {
		categoryIds := CategoryService.GetCategoryIdsForList(categoryId)
		if len(categoryIds) > 0 {
			cnd.In("category_id", categoryIds)
		} else {
			cnd.Eq("category_id", categoryId)
		}
	}
	if categoryId == constants.CategoryIdRecommend {
		cnd.Eq("recommend", true)
	}
	if qaStatus != "" {
		cnd.Eq("type", constants.TopicTypeQA)
		cnd.Eq("qa_status", qaStatus)
	}
	if sort == "latestPublish" {
		if cursor > 0 {
			cnd.Lt("id", cursor)
		}
		cnd.Eq("status", constants.StatusOk).Desc("id").Limit(limit)
	} else {
		if cursor > 0 {
			cnd.Lt("last_comment_time", cursor)
		}
		cnd.Eq("status", constants.StatusOk).Desc("last_comment_time").Limit(limit)
	}
	topics = repositories.TopicRepository.Find(sqls.DB(), cnd)
	if len(topics) > 0 {
		if sort == "latestPublish" {
			nextCursor = topics[len(topics)-1].Id
		} else {
			nextCursor = topics[len(topics)-1].LastCommentTime
		}
		hasMore = len(topics) >= limit
	} else {
		nextCursor = cursor
	}
	return
}

// _GetFollowTopics 关注帖子列表
func (s *topicService) _GetFollowTopics(userId int64, cursor int64) (topics []models.Topic, nextCursor int64, hasMore bool) {
	limit := constants.TopicListPageSize
	cnd := sqls.NewCnd().Eq("user_id", userId)
	cnd.Eq("data_type", constants.EntityTopic)
	if cursor > 0 {
		cnd.Lt("create_time", cursor)
	}
	cnd.Desc("create_time").Limit(limit)

	userFeeds := repositories.UserFeedRepository.Find(sqls.DB(), cnd)
	if len(userFeeds) > 0 {
		nextCursor = userFeeds[len(userFeeds)-1].CreateTime
		hasMore = len(userFeeds) >= limit
	} else {
		nextCursor = cursor
	}

	var topicIds []int64
	for _, item := range userFeeds {
		topicIds = append(topicIds, item.DataId)
	}
	topics = TopicService.GetTopicByIds(topicIds)

	return
}

// 指定标签下话题列表
func (s *topicService) GetTagTopics(tagId, cursor int64) (topics []models.Topic, nextCursor int64, hasMore bool) {
	limit := constants.TopicListPageSize
	topicTags := repositories.TopicTagRepository.Find(sqls.DB(), sqls.NewCnd().
		Eq("tag_id", tagId).
		Eq("status", constants.StatusOk).
		Desc("last_comment_time").Limit(limit))
	if len(topicTags) > 0 {
		nextCursor = topicTags[len(topicTags)-1].LastCommentTime

		var topicIds []int64
		for _, topicTag := range topicTags {
			topicIds = append(topicIds, topicTag.TopicId)
		}

		topicsMap := s.GetTopicInIds(topicIds)
		if topicsMap != nil {
			for _, topicTag := range topicTags {
				if topic, found := topicsMap[topicTag.TopicId]; found {
					topics = append(topics, topic)
				}
			}
		}
	} else {
		nextCursor = cursor
	}
	hasMore = len(topicTags) >= limit
	return
}

func (s *topicService) GetTopicByIds(topicIds []int64) (topics []models.Topic) {
	topicsMap := s.GetTopicInIds(topicIds)
	for _, topicId := range topicIds {
		topic, found := topicsMap[topicId]
		if found {
			topics = append(topics, topic)
		}
	}
	return
}

// GetTopicInIds 根据编号批量获取主题
func (s *topicService) GetTopicInIds(topicIds []int64) map[int64]models.Topic {
	if len(topicIds) == 0 {
		return nil
	}
	var topics []models.Topic
	sqls.DB().Where("id in (?)", topicIds).Find(&topics)

	topicsMap := make(map[int64]models.Topic, len(topics))
	for _, topic := range topics {
		topicsMap[topic.Id] = topic
	}
	return topicsMap
}

// 浏览数+1
func (s *topicService) IncrViewCount(topicId int64) {
	sqls.DB().Exec("update t_topic set view_count = view_count + 1 where id = ?", topicId)
}

// 当帖子被评论的时候，更新最后回复时间、回复数量+1
func (s *topicService) onComment(tx *gorm.DB, topicId int64, comment *models.Comment) error {
	if err := repositories.TopicRepository.Updates(tx, topicId, map[string]interface{}{
		"last_comment_time":    comment.CreateTime,
		"last_comment_user_id": comment.UserId,
		"comment_count":        gorm.Expr("comment_count + 1"),
	}); err != nil {
		return err
	}
	if err := tx.Exec("update t_topic_tag set last_comment_time = ?, last_comment_user_id = ? where topic_id = ?",
		comment.CreateTime, comment.UserId, topicId).Error; err != nil {
		return err
	}
	return nil
}

func (s *topicService) ScanByUser(userId int64, callback func(topics []models.Topic)) {
	var cursor int64 = 0
	for {
		list := repositories.TopicRepository.Find(sqls.DB(), sqls.NewCnd().
			Eq("user_id", userId).Gt("id", cursor).Asc("id").Limit(1000))
		if len(list) == 0 {
			break
		}
		cursor = list[len(list)-1].Id
		callback(list)
	}
}

func (s *topicService) Scan(callback func(topics []models.Topic)) {
	var cursor int64 = 0
	for {
		list := repositories.TopicRepository.Find(sqls.DB(), sqls.NewCnd().
			Gt("id", cursor).Asc("id").Limit(1000))
		if len(list) == 0 {
			break
		}
		cursor = list[len(list)-1].Id
		callback(list)
	}
}

// 倒序扫描
func (s *topicService) ScanDesc(callback func(topics []models.Topic)) {
	var cursor int64 = math.MaxInt64
	for {
		list := repositories.TopicRepository.Find(sqls.DB(), sqls.NewCnd().
			Lt("id", cursor).Desc("id").Limit(1000))
		if len(list) == 0 {
			break
		}
		cursor = list[len(list)-1].Id
		callback(list)
	}
}

// 倒序扫描
func (s *topicService) ScanDescWithDate(dateFrom, dateTo int64, callback func(topics []models.Topic)) {
	var cursor int64 = math.MaxInt64
	for {
		list := repositories.TopicRepository.Find(sqls.DB(), sqls.NewCnd().
			Cols("id", "status", "create_time", "update_time").
			Lt("id", cursor).Gte("create_time", dateFrom).Lt("create_time", dateTo).Desc("id").Limit(1000))
		if len(list) == 0 {
			break
		}
		cursor = list[len(list)-1].Id
		callback(list)
	}
}

func (s *topicService) GetUserTopics(userId, cursor int64) (topics []models.Topic, nextCursor int64, hasMore bool) {
	limit := constants.TopicListPageSize
	cnd := sqls.NewCnd()
	if userId > 0 {
		cnd.Eq("user_id", userId)
	}
	if cursor > 0 {
		cnd.Lt("id", cursor)
	}
	cnd.Eq("status", constants.StatusOk).Desc("id").Limit(limit)
	topics = repositories.TopicRepository.Find(sqls.DB(), cnd)
	if len(topics) > 0 {
		nextCursor = topics[len(topics)-1].Id
		hasMore = len(topics) >= limit
	} else {
		nextCursor = cursor
	}
	return
}

func (s *topicService) GetStickyTopics(categoryId int64, limit int, qaStatus string) []models.Topic {
	cnd := sqls.NewCnd().Eq("sticky", true).Eq("status", constants.StatusOk).Desc("sticky_time").Limit(limit)
	if categoryId > 0 {
		categoryIds := CategoryService.GetCategoryIdsForList(categoryId)
		if len(categoryIds) > 0 {
			cnd.In("category_id", categoryIds)
		} else {
			cnd.Eq("category_id", categoryId)
		}
	}
	if qaStatus != "" {
		cnd.Eq("type", constants.TopicTypeQA)
		cnd.Eq("qa_status", qaStatus)
	}
	return s.Find(cnd)
}

func (s *topicService) SetSticky(topicId int64, sticky bool) error {
	topic := s.Get(topicId)
	if topic == nil || topic.Status != constants.StatusOk {
		return errors.New(locales.Get("topic.topic_not_found"))
	}
	if topic.Sticky == sticky {
		return nil
	}
	if sticky {
		return s.Updates(topicId, map[string]interface{}{
			"sticky":      true,
			"sticky_time": dates.NowTimestamp(),
		})
	} else {
		return s.Updates(topicId, map[string]interface{}{
			"sticky": false,
		})
	}
}

func (s *topicService) AcceptAnswer(topicId, commentId, userId int64, isAdmin bool) error {
	topic := s.Get(topicId)
	if topic == nil || topic.Status != constants.StatusOk {
		return errors.New(locales.Get("common.not_found"))
	}
	if topic.Type != constants.TopicTypeQA {
		return errors.New(locales.Get("topic.type_not_supported"))
	}
	if topic.UserId != userId && !isAdmin {
		return errors.New(locales.Get("topic.no_permission"))
	}

	comment := CommentService.Get(commentId)
	if comment == nil || comment.Status != constants.StatusOk ||
		comment.EntityType != constants.EntityTopic || comment.EntityId != topic.Id {
		return errors.New(locales.Get("common.not_found"))
	}

	now := dates.NowTimestamp()
	var paid int
	var changed bool
	if err := sqls.WithTransaction(func(ctx *sqls.TxContext) error {
		result := ctx.Tx.Model(&models.Topic{}).
			Where("id = ? AND status = ? AND accepted_comment_id <> ?", topic.Id, constants.StatusOk, comment.Id).
			Updates(map[string]interface{}{
				"accepted_comment_id": comment.Id,
				"qa_status":           constants.QaStatusSolved,
				"solved_at":           now,
			})
		if result.Error != nil || result.RowsAffected == 0 {
			return result.Error
		}
		changed = true
		if topic.BountyScore > 0 && comment.UserId != topic.UserId {
			var err error
			paid, err = settleBounty(ctx, topic, comment.UserId, constants.SourceTypeQaBounty, locales.Get("topic.bounty_reward"))
			return err
		}
		return nil
	}); err != nil {
		return err
	}
	if !changed {
		return nil
	}

	search.UpdateTopicIndex(s.Get(topic.Id))

	event.Send(event.QaAnswerAcceptedEvent{
		BountyScore: paid,
		UserId:      comment.UserId,
		TopicId:     topic.Id,
		CommentId:   comment.Id,
		CreateTime:  now,
	})
	return nil
}

func (s *topicService) UnacceptAnswer(topicId, userId int64, isAdmin bool) error {
	topic := s.Get(topicId)
	if topic == nil || topic.Status != constants.StatusOk {
		return errors.New(locales.Get("common.not_found"))
	}
	if topic.Type != constants.TopicTypeQA {
		return errors.New(locales.Get("topic.type_not_supported"))
	}
	if topic.UserId != userId && !isAdmin {
		return errors.New(locales.Get("topic.no_permission"))
	}

	return s.Updates(topic.Id, map[string]interface{}{
		"accepted_comment_id": 0,
		"qa_status":           constants.QaStatusUnsolved,
		"solved_at":           0,
	})
}

func (s *topicService) ForceSetQaStatus(topicId int64, qaStatus constants.QaStatus) error {
	topic := s.Get(topicId)
	if topic == nil || topic.Status != constants.StatusOk {
		return errors.New(locales.Get("common.not_found"))
	}
	if topic.Type != constants.TopicTypeQA {
		return errors.New(locales.Get("topic.type_not_supported"))
	}

	columns := map[string]interface{}{
		"qa_status": qaStatus,
	}
	if qaStatus == constants.QaStatusSolved {
		columns["solved_at"] = dates.NowTimestamp()
	} else {
		columns["solved_at"] = 0
		columns["accepted_comment_id"] = 0
	}
	return s.Updates(topic.Id, columns)
}
