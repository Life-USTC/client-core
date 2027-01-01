package portal

import (
	"context"
	"net/url"
	"strings"
)

const journalHost = "just.ustc.edu.cn"

// JournalArticle contains the public bibliographic metadata of a JUST article.
// Titles, abstracts, and keywords are returned as plain text.
type JournalArticle struct {
	ID           string           `json:"id"`
	DOI          string           `json:"doi,omitempty"`
	TitleZh      string           `json:"titleZh,omitempty"`
	TitleEn      string           `json:"titleEn,omitempty"`
	SubtitleZh   string           `json:"subtitleZh,omitempty"`
	SubtitleEn   string           `json:"subtitleEn,omitempty"`
	AbstractZh   string           `json:"abstractZh,omitempty"`
	AbstractEn   string           `json:"abstractEn,omitempty"`
	Year         string           `json:"year,omitempty"`
	Volume       string           `json:"volume,omitempty"`
	Issue        string           `json:"issue,omitempty"`
	Pages        string           `json:"pages,omitempty"`
	PreprintDate string           `json:"preprintDate,omitempty"`
	Keywords     []JournalKeyword `json:"keywords,omitempty"`
}

// JournalKeyword is a bilingual keyword or phrase.
type JournalKeyword struct {
	Zh string `json:"zh,omitempty"`
	En string `json:"en,omitempty"`
}

// JournalTopic is a featured collection in the journal's topic list.
type JournalTopic struct {
	ID             string `json:"id"`
	TitleZh        string `json:"titleZh,omitempty"`
	TitleEn        string `json:"titleEn,omitempty"`
	IntroductionZh string `json:"introductionZh,omitempty"`
	IntroductionEn string `json:"introductionEn,omitempty"`
	AbstractZh     string `json:"abstractZh,omitempty"`
	AbstractEn     string `json:"abstractEn,omitempty"`
	ArticleCount   int    `json:"articleCount"`
}

// JournalPage reports the journal provider's pagination metadata and records.
type JournalPage[T any] struct {
	Page       int `json:"page"`
	PageSize   int `json:"pageSize"`
	Total      int `json:"total"`
	TotalPages int `json:"totalPages"`
	Records    []T `json:"records"`
}

type journalArticleWire struct {
	ID           string `json:"id"`
	DOI          string `json:"doi"`
	TitleZh      string `json:"titleCn"`
	TitleEn      string `json:"titleEn"`
	SubtitleZh   string `json:"subTitleCn"`
	SubtitleEn   string `json:"subTitleEn"`
	AbstractZh   string `json:"abstractinfoCn"`
	AbstractEn   string `json:"abstractinfoEn"`
	Year         string `json:"year"`
	Volume       string `json:"volume"`
	Issue        string `json:"issue"`
	Pages        string `json:"page"`
	PreprintDate string `json:"preprintDate"`
	Keywords     []struct {
		Zh string `json:"keywordCn"`
		En string `json:"keywordEn"`
	} `json:"keywords"`
}

func (a journalArticleWire) article() JournalArticle {
	out := JournalArticle{
		ID: a.ID, DOI: strings.TrimSpace(a.DOI),
		TitleZh: plainText(a.TitleZh), TitleEn: plainText(a.TitleEn),
		SubtitleZh: plainText(a.SubtitleZh), SubtitleEn: plainText(a.SubtitleEn),
		AbstractZh: plainText(a.AbstractZh), AbstractEn: plainText(a.AbstractEn),
		Year: a.Year, Volume: a.Volume, Issue: a.Issue,
		Pages: a.Pages, PreprintDate: a.PreprintDate,
	}
	for _, keyword := range a.Keywords {
		zh, en := plainText(keyword.Zh), plainText(keyword.En)
		if zh != "" || en != "" {
			out.Keywords = append(out.Keywords, JournalKeyword{Zh: zh, En: en})
		}
	}
	return out
}

type journalRecommendationWire struct {
	Data *journalArticleWire `json:"data"`
}

type journalTopicWire struct {
	ID             string `json:"id"`
	TitleZh        string `json:"virtualTopicNameCn"`
	TitleEn        string `json:"virtualTopicNameEn"`
	IntroductionZh string `json:"virtualTopicIntroductionCn"`
	IntroductionEn string `json:"virtualTopicIntroductionEn"`
	AbstractZh     string `json:"virtualTopicAbstractCn"`
	AbstractEn     string `json:"virtualTopicAbstractEn"`
	ArticleCount   int    `json:"count"`
}

func (t journalTopicWire) topic() JournalTopic {
	return JournalTopic{
		ID: t.ID, ArticleCount: t.ArticleCount,
		TitleZh: plainText(t.TitleZh), TitleEn: plainText(t.TitleEn),
		IntroductionZh: plainText(t.IntroductionZh), IntroductionEn: plainText(t.IntroductionEn),
		AbstractZh: plainText(t.AbstractZh), AbstractEn: plainText(t.AbstractEn),
	}
}

type journalPager[W any] struct {
	Page       int  `json:"currentpage"`
	PageSize   int  `json:"maxresult"`
	Total      *int `json:"totalrecord"`
	TotalPages int  `json:"totalpage"`
	Records    []*W `json:"records"`
}

// JournalRecommendedArticles reads the journal homepage recommendations.
func (c *Client) JournalRecommendedArticles(ctx context.Context, in Page) (JournalPage[JournalArticle], error) {
	form, err := journalForm(in, 8, "maxresult")
	if err != nil {
		return JournalPage[JournalArticle]{}, err
	}
	form.Set("id", "")
	form.Set("recommendId", "3")
	form.Set("language", "en")
	form.Set("type", "")
	return fetchJournalPage(ctx, c, "/data/article/recommend", form, func(row journalRecommendationWire) (JournalArticle, bool) {
		if row.Data == nil {
			return JournalArticle{}, false
		}
		return row.Data.article(), true
	})
}

// JournalTopCitedArticles reads the journal's most-cited article list.
func (c *Client) JournalTopCitedArticles(ctx context.Context, in Page) (JournalPage[JournalArticle], error) {
	form, err := journalForm(in, 8, "max")
	if err != nil {
		return JournalPage[JournalArticle]{}, err
	}
	form.Set("type", "top_cited")
	return fetchJournalPage(ctx, c, "/data/article/topArticles", form, func(row journalArticleWire) (JournalArticle, bool) {
		return row.article(), true
	})
}

// JournalTopics reads the top-level collections shown by the journal.
func (c *Client) JournalTopics(ctx context.Context, in Page) (JournalPage[JournalTopic], error) {
	form, err := journalForm(in, 12, "max")
	if err != nil {
		return JournalPage[JournalTopic]{}, err
	}
	form.Set("language", "en")
	form.Set("virtualTopicType", "0")
	form.Set("searchCond", `[{"dataType":"integer_","paramName":"level","operate":"=","paramValue":1}]`)
	return fetchJournalPage(ctx, c, "/data/topic/topicList", form, func(row journalTopicWire) (JournalTopic, bool) {
		return row.topic(), true
	})
}

func journalForm(in Page, defaultSize int, sizeKey string) (url.Values, error) {
	page, err := in.values(defaultSize)
	if err != nil {
		return nil, err
	}
	return url.Values{
		"currentpage": {page.Get("page")},
		sizeKey:       {page.Get("pageSize")},
	}, nil
}

func fetchJournalPage[W, T any](ctx context.Context, c *Client, path string, form url.Values, convert func(W) (T, bool)) (JournalPage[T], error) {
	var wire struct {
		Result string `json:"result"`
		Data   struct {
			Pager journalPager[W] `json:"pagerFilter"`
		} `json:"data"`
	}
	if err := c.postForm(ctx, journalHost, path, form, &wire); err != nil {
		return JournalPage[T]{}, err
	}
	pager := wire.Data.Pager
	if wire.Result != "success" || pager.Total == nil || *pager.Total < 0 || pager.Records == nil {
		return JournalPage[T]{}, ErrResponse
	}
	out := JournalPage[T]{
		Page: pager.Page, PageSize: pager.PageSize, Total: *pager.Total,
		TotalPages: pager.TotalPages, Records: make([]T, 0, len(pager.Records)),
	}
	for _, row := range pager.Records {
		if row == nil {
			return JournalPage[T]{}, ErrResponse
		}
		item, ok := convert(*row)
		if !ok {
			return JournalPage[T]{}, ErrResponse
		}
		out.Records = append(out.Records, item)
	}
	return out, nil
}

func journalOperations() []Operation {
	return []Operation{
		operation("journal.recommended", "查询中国科大学报推荐文章", (*Client).JournalRecommendedArticles),
		operation("journal.cited", "查询中国科大学报高被引文章", (*Client).JournalTopCitedArticles),
		operation("journal.topics", "查询中国科大学报专题", (*Client).JournalTopics),
	}
}
