package main

type replayResponse struct {
	ContinuationContents *continuationContents `json:"continuationContents"`
}

type continuationContents struct {
	LiveChatContinuation *liveChatContinuation `json:"liveChatContinuation"`
}

type liveChatContinuation struct {
	Continuations []continuationWrapper `json:"continuations"`
	Actions       []replayAction        `json:"actions"`
}

type continuationWrapper struct {
	LiveChatReplayContinuationData *continuationData `json:"liveChatReplayContinuationData"`
}

type continuationData struct {
	Continuation string `json:"continuation"`
}

type replayAction struct {
	ReplayChatItemAction *replayChatItemAction `json:"replayChatItemAction"`
}

type replayChatItemAction struct {
	VideoOffsetTimeMsec string        `json:"videoOffsetTimeMsec"`
	Actions             []innerAction `json:"actions"`
}

type innerAction struct {
	AddChatItemAction *addChatItemAction `json:"addChatItemAction"`
}

type addChatItemAction struct {
	Item chatItem `json:"item"`
}

type chatItem struct {
	LiveChatPaidMessageRenderer *paidRenderer `json:"liveChatPaidMessageRenderer"`
	LiveChatPaidStickerRenderer *paidRenderer `json:"liveChatPaidStickerRenderer"`
}

type paidRenderer struct {
	PurchaseAmountText textRun `json:"purchaseAmountText"`
	AuthorName         textRun `json:"authorName"`
}

type textRun struct {
	SimpleText string `json:"simpleText"`
}

type replayRequest struct {
	Context      replayContext `json:"context"`
	Continuation string        `json:"continuation"`
}

type replayContext struct {
	Client replayClient `json:"client"`
}

type replayClient struct {
	ClientName    string `json:"clientName"`
	ClientVersion string `json:"clientVersion"`
}

func (resp *replayResponse) liveChatContinuation() *liveChatContinuation {
	if resp.ContinuationContents == nil {
		return nil
	}
	return resp.ContinuationContents.LiveChatContinuation
}

func (item chatItem) paidRenderer() *paidRenderer {
	if item.LiveChatPaidMessageRenderer != nil {
		return item.LiveChatPaidMessageRenderer
	}
	return item.LiveChatPaidStickerRenderer
}
