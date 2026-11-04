package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"strings"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/binary/proto"
	"go.mau.fi/whatsmeow/proto/waCommon"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

func albumChild(image *waProto.ImageMessage, parent *waCommon.MessageKey, index int) *waProto.Message {
	return &waProto.Message{
		ImageMessage: image,
		MessageContextInfo: &waProto.MessageContextInfo{
			MessageAssociation: &waE2E.MessageAssociation{
				AssociationType:  waE2E.MessageAssociation_MEDIA_ALBUM.Enum(),
				ParentMessageKey: parent,
				MessageIndex:     proto.Int32(int32(index)),
			},
		},
	}
}

// All files are validated by the handler and uploaded before the album is
// announced. A failure after the parent send returns its ID: never resend the
// whole album automatically after a partial or ambiguous network failure.
func sendWhatsAppAlbum(client *whatsmeow.Client, messageStore *MessageStore, req SendMessageRequest) (bool, string, string) {
	if !client.IsConnected() {
		return false, "Not connected to WhatsApp", ""
	}
	jid, err := resolveRecipientJID(client, req.Recipient)
	if err != nil {
		return false, err.Error(), ""
	}
	storageJID, err := types.ParseJID(req.Recipient)
	if err != nil || !strings.Contains(req.Recipient, "@") {
		storageJID = types.NewJID(req.Recipient, types.DefaultUserServer)
	}
	storageJID = resolveUserJID(client, storageJID, types.EmptyJID)
	settings, err := messageStore.GetChatEphemeralSettings(storageJID.String())
	if err != nil && err != sql.ErrNoRows {
		return false, fmt.Sprintf("Error loading chat settings: %v", err), ""
	}
	uploads := make([]whatsmeow.UploadResponse, len(req.MediaPaths))
	images := make([]*waProto.ImageMessage, len(req.MediaPaths))
	for i, path := range req.MediaPaths {
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return false, fmt.Sprintf("Read album image %d: %v", i+1, readErr), ""
		}
		dimensions, _, decodeErr := image.DecodeConfig(bytes.NewReader(data))
		if decodeErr != nil {
			return false, fmt.Sprintf("Invalid album image %d: %v", i+1, decodeErr), ""
		}
		upload, uploadErr := client.Upload(context.Background(), data, whatsmeow.MediaImage)
		if uploadErr != nil {
			return false, fmt.Sprintf("Upload album image %d: %v", i+1, uploadErr), ""
		}
		uploads[i] = upload
		_, mimeType, _ := classifyMediaPath(path)
		images[i] = &waProto.ImageMessage{
			Width: proto.Uint32(uint32(dimensions.Width)), Height: proto.Uint32(uint32(dimensions.Height)),
			Mimetype: proto.String(mimeType), URL: &upload.URL, DirectPath: &upload.DirectPath,
			MediaKey: upload.MediaKey, FileEncSHA256: upload.FileEncSHA256,
			FileSHA256: upload.FileSHA256, FileLength: &upload.FileLength,
		}
	}
	images[0].Caption = proto.String(req.Message)
	images[0].ContextInfo = &waProto.ContextInfo{MentionedJID: resolveMentionJIDs(client, req.Mentions)}
	secret := make([]byte, 32)
	if _, err = rand.Read(secret); err != nil {
		return false, err.Error(), ""
	}
	parent := &waProto.Message{
		AlbumMessage:       &waE2E.AlbumMessage{ExpectedImageCount: proto.Uint32(uint32(len(images))), ExpectedVideoCount: proto.Uint32(0)},
		MessageContextInfo: &waProto.MessageContextInfo{MessageSecret: secret},
	}
	applyChatEphemeralSettings(parent, settings)
	sent, err := client.SendMessage(context.Background(), jid, parent)
	if err != nil {
		return false, fmt.Sprintf("Album send failed; delivery uncertain: %v", err), ""
	}
	parentKey := &waCommon.MessageKey{RemoteJID: proto.String(jid.String()), FromMe: proto.Bool(true), ID: proto.String(sent.ID)}
	_ = messageStore.StoreChat(storageJID.String(), "", sent.Timestamp)
	_ = messageStore.StoreMessage(sent.ID, storageJID.String(), client.Store.ID.User,
		fmt.Sprintf("[Album: %d images] %s", len(images), req.Message), sent.Timestamp, true,
		"", "", "", nil, nil, nil, 0, "")
	for i, image := range images {
		msg := albumChild(image, parentKey, i)
		applyChatEphemeralSettings(msg, settings)
		child, sendErr := client.SendMessage(context.Background(), jid, msg)
		if sendErr != nil {
			return false, fmt.Sprintf("Album %s stopped at image %d; do not retry automatically: %v", sent.ID, i+1, sendErr), sent.ID
		}
		mediaType, filename, url, key, sha, encSHA, length := outboundMediaRow(req.MediaPaths[i], uploads[i])
		if storeErr := messageStore.StoreMessage(child.ID, storageJID.String(), client.Store.ID.User,
			image.GetCaption(), child.Timestamp, true, mediaType, filename, url, key, sha, encSHA, length, ""); storeErr != nil {
			fmt.Printf("Warning: failed to persist album image: %v\n", storeErr)
		}
	}
	return true, "Album sent", sent.ID
}
