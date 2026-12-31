package messenger

import (
	"errors"
	"slices"
	"strings"

	"leafen.org/leafen/leafen-messenger/messenger/appdoc"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// What an agent's person is asked before it does what administrators alone
// do: whom it puts in which place, what it opens to whom, what is deleted
// for good. An installed app does none of it (installed_apps.go).

var adminQuestions = map[string]asking{
	"admin.users.setOwner":                           {ko: "소유자로 만들기", en: "Make someone an owner", once: true, about: (*question).member},
	"admin.users.setAdmin":                           {ko: "관리자로 만들기", en: "Make someone an administrator", about: (*question).member},
	"admin.users.setRegular":                         {ko: "일반 멤버로 바꾸기", en: "Make someone a regular member", about: (*question).member},
	"admin.users.setGuest":                           {ko: "게스트로 바꾸기", en: "Make someone a guest", about: (*question).member},
	"admin.users.setExpiration":                      {ko: "게스트의 기한 바꾸기", en: "Change until when someone is a guest", about: (*question).member},
	"admin.users.remove":                             {ko: "멤버 비활성화", en: "Deactivate a member", about: (*question).member},
	"admin.users.deactivate":                         {ko: "멤버 비활성화", en: "Deactivate a member", about: (*question).member},
	"admin.users.restore":                            {ko: "멤버 다시 활성화", en: "Activate a member again", about: (*question).member},
	"admin.users.access.pause":                       {ko: "프런트라인 멤버의 액세스 일시 중지", en: "Pause frontline members’ access", about: (*question).signedOut},
	"admin.users.access.resume":                      {ko: "프런트라인 멤버의 액세스 재개", en: "Resume frontline members’ access", about: (*question).signedOut},
	"admin.users.setFrontline":                       {ko: "프런트라인 멤버로 바꾸기", en: "Make someone a frontline member", about: (*question).member},
	"admin.frontline.set":                            {ko: "프런트라인 액세스 관리 켜거나 끄기", en: "Turn frontline access on or off", once: true, about: (*question).frontlineSwitched},
	"admin.users.invite":                             {ko: "워크스페이스에 초대", en: "Invite someone to the workspace", about: (*question).inviting},
	"admin.users.assign":                             {ko: "워크스페이스에 사람 넣기", en: "Put someone in a workspace", about: (*question).member},
	"admin.users.session.reset":                      {ko: "로그인 끝내기", en: "Log someone out", about: (*question).signedOut},
	"admin.users.session.resetBulk":                  {ko: "여러 사람의 로그인 끝내기", en: "Log several people out", about: (*question).signedOut},
	"admin.users.session.invalidate":                 {ko: "기기 하나의 로그인 끝내기", en: "Log someone out on one device", about: (*question).signedOutThere},
	"admin.inviteRequests.approve":                   {ko: "초대 요청 승인", en: "Approve a request to invite someone", about: (*question).inviteRequest},
	"admin.roles.addAssignments":                     {ko: "채널 관리자로 만들기", en: "Make people channel managers", about: (*question).managers},
	"admin.roles.removeAssignments":                  {ko: "채널 관리자에서 빼기", en: "Make people channel managers no longer", about: (*question).managers},
	"admin.usergroups.create":                        {ko: "사용자 그룹 만들기", en: "Make a user group", about: (*question).adminGroup},
	"admin.usergroups.update":                        {ko: "사용자 그룹 바꾸기", en: "Change a user group", about: (*question).adminGroup},
	"admin.usergroups.addUsers":                      {ko: "사용자 그룹에 사람 추가", en: "Add people to a user group", about: (*question).adminGroup},
	"admin.usergroups.removeUsers":                   {ko: "사용자 그룹에서 사람 빼기", en: "Remove people from a user group", about: (*question).adminGroup},
	"admin.usergroups.addChannels":                   {ko: "사용자 그룹의 사람들을 채널에 넣기", en: "Put a user group’s people in channels", about: (*question).adminGroup},
	"admin.usergroups.removeChannels":                {ko: "사용자 그룹의 채널 빼기", en: "Take channels from a user group", about: (*question).adminGroup},
	"admin.usergroups.addTeams":                      {ko: "그룹을 워크스페이스에 연결", en: "Connect a group to workspaces", about: (*question).adminGroup},
	"admin.usergroups.uploadUsers":                   {ko: "파일로 사용자 그룹에 사람 추가", en: "Add people to a user group from a file", about: (*question).adminGroup},
	"admin.usergroups.removeTeams":                   {ko: "워크스페이스에서 그룹 연결 끊기", en: "Disconnect a group from workspaces", about: (*question).adminGroup},
	"admin.conversations.restrictAccess.addGroup":    {ko: "비공개 채널을 그룹의 사람만 쓰게 하기", en: "Keep a private channel to a group’s people", about: (*question).accessGroup},
	"admin.conversations.restrictAccess.removeGroup": {ko: "비공개 채널에서 그룹 빼기", en: "Take a group off a private channel", about: (*question).accessGroup},

	"admin.conversations.archive":              {ko: "채널 보관", en: "Archive a channel", about: (*question).anyChannels},
	"admin.conversations.bulkArchive":          {ko: "채널 여러 개 보관", en: "Archive several channels", about: (*question).anyChannels},
	"admin.conversations.unarchive":            {ko: "채널 보관 취소", en: "Bring back an archived channel", about: (*question).anyChannels},
	"admin.conversations.rename":               {ko: "채널 이름 바꾸기", en: "Rename a channel", about: (*question).anyChannels},
	"admin.conversations.delete":               {ko: "채널 영구 삭제", en: "Delete a channel for good", final: true, once: true, about: (*question).erased},
	"admin.conversations.bulkDelete":           {ko: "채널 여러 개 영구 삭제", en: "Delete several channels for good", final: true, once: true, about: (*question).erased},
	"admin.conversations.invite":               {ko: "채널에 사용자 추가", en: "Add people to a channel", about: (*question).anyChannels},
	"admin.conversations.kick":                 {ko: "채널에서 사람 빼기", en: "Remove people from a channel", about: (*question).anyChannels},
	"admin.conversations.convertToPublic":      {ko: "비공개 채널을 공개로 바꾸기", en: "Make a private channel public", once: true, about: (*question).privacy},
	"admin.conversations.convertToPrivate":     {ko: "공개 채널을 비공개로 바꾸기", en: "Make a public channel private", about: (*question).privacy},
	"admin.conversations.setTeams":             {ko: "채널을 다른 워크스페이스와 공유", en: "Share a channel with other workspaces", once: true, about: (*question).opened},
	"admin.conversations.bulkMove":             {ko: "채널을 다른 워크스페이스로 옮기기", en: "Move channels to another workspace", about: (*question).moved},
	"admin.conversations.setConversationPrefs": {ko: "채널 설정 바꾸기", en: "Change a channel’s settings", about: (*question).channelPrefs},
	"admin.conversations.setCustomRetention":   {ko: "채널 메시지 보존 기간 바꾸기", en: "Change how long a channel keeps messages", once: true, about: (*question).retention},

	"admin.rules.set":                         {ko: "워크스페이스 설정 바꾸기", en: "Change the workspace’s settings", once: true, about: (*question).workspaceRules},
	"admin.settings.set":                      {ko: "워크스페이스의 이름·이메일 표시와 기본 설정 바꾸기", en: "Change how the workspace shows names and emails, and its defaults", once: true, about: (*question).workspaceSettings},
	"admin.settings.setDomain":                {ko: "워크스페이스 URL 바꾸기", en: "Change the workspace’s URL", once: true, about: (*question).workspaceDomain},
	"admin.accountTypes.set":                  {ko: "계정 유형이 할 수 있는 일 바꾸기", en: "Change what an account type may do", once: true, about: (*question).accountType},
	"admin.teams.settings.setDiscoverability": {ko: "워크스페이스를 찾아 참여할 수 있는 사람 바꾸기", en: "Change who finds a workspace to join", once: true, about: (*question).foundBy},
	"admin.workspace.delete":                  {ko: "워크스페이스 영구 삭제", en: "Delete the workspace for good", final: true, once: true, always: true, about: (*question).wholeWorkspace},
	"admin.workspace.transferOwnership":       {ko: "워크스페이스 소유권 이전", en: "Transfer the workspace’s ownership", once: true, always: true, about: (*question).ownership},
	"admin.organization.transferOwnership":    {ko: "조직 소유권 이전", en: "Transfer the organization’s ownership", once: true, always: true, about: (*question).orgOwnership},
	"admin.emoji.remove":                      {ko: "사용자 지정 이모티콘 제거", en: "Delete a custom emoji", final: true, about: (*question).emoji},
	"admin.apps.approve":                      {ko: "앱 승인", en: "Approve an app", about: (*question).appPolicy},
	"admin.apps.uninstall":                    {ko: "앱 제거", en: "Take an app out", about: (*question).appLeaves},
	"admin.workflows.unpublish":               {ko: "워크플로 게시 취소", en: "Unpublish workflows", about: (*question).anyWorkflows},
	"admin.workflows.collaborators.add":       {ko: "워크플로에 관리자 추가", en: "Have people manage workflows", about: (*question).anyWorkflows},
	"admin.workflows.collaborators.remove":    {ko: "워크플로에서 관리자 빼기", en: "Have people manage workflows no longer", about: (*question).anyWorkflows},

	"admin.legalHolds.release": {ko: "법적 보존 해제", en: "Release a legal hold", final: true, once: true, about: (*question).hold},
	"admin.discovery.create":   {ko: "준법 내보내기", en: "Gather conversations for a case", once: true, about: (*question).discovery},
	"admin.export.link":        {ko: "워크스페이스 데이터 내보내기", en: "Export the workspace’s data", once: true, about: (*question).exported},
	"admin.dlp.alerts.resolve": {ko: "데이터 손실 방지 알림 처리", en: "Settle a DLP alert", about: (*question).alert},
	"admin.dlp.rules.remove":   {ko: "데이터 손실 방지 규칙 삭제", en: "Delete a DLP rule", final: true, about: (*question).dlpRule},
	"admin.barriers.delete":    {ko: "정보 차단 삭제", en: "Take an information barrier away", once: true, about: (*question).barrier},

	"apps.install":           {ko: "앱 설치", en: "Install an app", about: (*question).appInstalled},
	"apps.remove":            {ko: "앱 제거", en: "Take an app out", about: (*question).appLeaves},
	"apps.manifest.delete":   {ko: "앱 영구 삭제", en: "Delete an app for good", final: true, once: true, about: (*question).ownApp},
	"apps.collaborators.add": {ko: "앱을 돌보는 사람 추가", en: "Have someone look after an app", about: (*question).ownApp},
	"apps.collaborators.set": {ko: "앱을 돌보는 사람 바꾸기", en: "Change who looks after an app", about: (*question).ownApp},
	"apps.secrets.renew":     {ko: "앱의 비밀 새로 만들기", en: "Replace an app’s secret", final: true, once: true, about: (*question).appSecret},
	"apps.tokens.create":     {ko: "앱 토큰 만들기", en: "Make an app’s token", once: true, about: (*question).ownApp},
	"apps.tokens.revoke":     {ko: "앱 수준 토큰 철회", en: "Revoke an app-level token", final: true, about: (*question).appToken},
	"apps.tokens.revokeAll":  {ko: "앱의 OAuth 토큰 모두 철회", en: "Revoke all of an app’s OAuth tokens", final: true, once: true, about: (*question).appTokens},
	"apps.webhooks.create":   {ko: "들어오는 웹훅 만들기", en: "Make an incoming webhook", about: (*question).webhookMade},
	"bridges.connect":        {ko: "Slack 워크스페이스 연결", en: "Connect a Slack workspace", once: true},
	"bridges.add":            {ko: "채널을 Slack 채널과 연결", en: "Join a channel to one on Slack", once: true, about: (*question).bridged},
	"bridges.resume":         {ko: "멈춘 채널을 Slack 채널과 다시 연결", en: "Reconnect a channel to one on Slack", once: true, about: (*question).resumed},
	"imports.people.claim":   {ko: "가져온 사람이 누구인지 정하기", en: "Say who an imported person is", final: true, about: (*question).claimed},
	"imports.remove":         {ko: "가져온 항목 제거", en: "Reverse an import", final: true, once: true, about: (*question).reversed},
	"team.profile.set":       {ko: "프로필 칸 바꾸기", en: "Change the profile’s fields", about: (*question).profileFields},
}

func (asked *question) member() error {
	to := map[string]string{"admin.users.setOwner": "owner", "admin.users.setAdmin": "admin", "admin.users.setRegular": "member"}[asked.call.Method]
	if to != "" {
		if whole, err := asked.web.overWhole(asked.ctx, asked.call); err != nil {
			return err
		} else if whole {
			return asked.orgRole(to)
		}
	}
	person, err := asked.me.data.PersonByID(asked.ctx, asked.me.workspace, arg(asked.call, "user_id"))
	if err != nil {
		return found(err, "user_not_found")
	}
	if err := asked.toward(person); err != nil {
		return err
	}
	if nothing, err := asked.alreadySo(person, to); err != nil {
		return err
	} else if nothing {
		return errNothingToAsk
	}
	switch asked.call.Method {
	case "admin.users.setAdmin", "admin.users.setRegular", "admin.users.setGuest":
		// One it wouldn't give isn't asked for.
		if stands, err := asked.me.data.RoleStands(asked.ctx, asked.me.workspace, person.PK, to); err != nil {
			return err
		} else if stands {
			return roleRefusal(store.ErrOrganizationRole)
		}
	case "admin.users.assign":
		if !flag(asked.call, "is_restricted") && !flag(asked.call, "is_ultra_restricted") {
			break
		}
		if looks, err := asked.me.data.NoGuest(asked.ctx, asked.me.workspace.ID, person.PK); err != nil {
			return err
		} else if looks {
			return roleRefusal(store.ErrOrganizationRole)
		}
	case "admin.users.remove", "admin.users.deactivate":
		if held, err := asked.me.data.OnlyPlaceHeld(asked.ctx, asked.me.workspace, person.PK); err != nil {
			return err
		} else if err := asked.web.staysHeld(asked.ctx, asked.me, held); err != nil {
			return err
		}
	}
	switch asked.call.Method {
	case "admin.users.setGuest":
		places, err := asked.places("channel_ids")
		if err != nil {
			return err
		}
		asked.add("이 워크스페이스에서는 이 채널만 보게 됩니다: %s", "In this workspace they then read these channels alone: %s", places)
		if err := asked.channelsLeft(person); err != nil {
			return err
		}
	case "admin.users.assign":
		if team := arg(asked.call, "team_id"); team != "" {
			return asked.inPlaces([]string{team})
		}
	case "admin.users.setExpiration":
		until, err := number(asked.call, "expiration_ts", 0)
		if err != nil {
			return slackapi.Refuse("invalid_expiration")
		}
		if until == 0 {
			asked.add("기한 없이 게스트로 있게 됩니다.", "They are a guest with no end.")
		} else {
			asked.add("게스트로 있는 기한: %s", "A guest until: %s", asked.when(int64(until)))
		}
	case "admin.users.setFrontline":
		if !flag(asked.call, "frontline") {
			asked.does("프런트라인 멤버에서 해제", "Make someone a regular member again")
		}
	case "admin.users.remove", "admin.users.deactivate":
		asked.add("더 들어올 수 없고, 쓴 글은 남습니다.", "They can’t come in any more; what they wrote stays.")
	}
	return nil
}

// alreadySo says whether a call has someone be what they are: given the role that
// is their own there (to), put out though they are, or let in again.
func (asked *question) alreadySo(person store.Person, to string) (bool, error) {
	switch asked.call.Method {
	case "admin.users.remove", "admin.users.deactivate":
		return person.Deactivated, nil
	case "admin.users.restore":
		return !person.Deactivated, nil
	}
	if to == "" || person.Role != to {
		return false, nil
	}
	// One theirs in the organization may be less there by itself.
	whole, err := asked.me.data.OrgRole(asked.ctx, asked.me.workspace.Org, person.PK)
	return !isAdmin(whole), err
}

// signedOut names whose sign-ins a call ends, and where.
func (asked *question) signedOut() error {
	people := []store.Person{}
	for _, id := range signedOutBy(asked.call) {
		person, err := asked.me.data.PersonByID(asked.ctx, asked.me.workspace, id)
		if err != nil {
			return found(err, "user_not_found")
		}
		people = append(people, person)
	}
	if err := asked.toward(people...); err != nil {
		return err
	}
	switch {
	case asked.call.Method == adminUsersAccessPauseMethod:
		asked.add("메신저를 열거나 알림을 받을 수 없지만, 로그인과 메시지는 그대로 남습니다.", "They can’t open the messenger or get its notifications, but keep their login and messages.")
	case asked.call.Method == adminUsersAccessResumeMethod:
		asked.add("다시 메신저를 열고 알림을 받을 수 있습니다.", "They can open the messenger and get its notifications again.")
	case asked.call.Method == "admin.users.session.invalidate":
		asked.add("그 기기에서 다시 로그인해야 합니다.", "They log in again on that device.")
	case arg(asked.call, "mobile_only") == "true":
		asked.add("휴대폰·태블릿에서 다시 로그인해야 합니다.", "They log in again on their phones and tablets.")
	case arg(asked.call, "web_only") == "true":
		asked.add("브라우저·컴퓨터 앱에서 다시 로그인해야 합니다.", "They log in again in browsers and the computer app.")
	default:
		asked.add("모든 기기에서 다시 로그인해야 합니다.", "They log in again on every device.")
	}
	return nil
}

// found is a channel a call names, as whoever looks after it finds it, or
// whoever is in it.
func (asked *question) found(id string) (store.Channel, error) {
	channel, err := asked.web.anyChannel(asked.ctx, asked.me, id)
	if refusal := (*slackapi.Error)(nil); errors.As(err, &refusal) {
		return asked.me.data.ConversationByID(asked.ctx, asked.me.user.PK, asked.me.workspace, id)
	}
	return channel, err
}

// places are the channels a call names, one its person can't see by the ID it
// is named by.
func (asked *question) places(field string) (string, error) {
	named, err := names(asked.call, field)
	if err != nil {
		return "", err
	}
	places := []string{}
	for _, id := range named {
		channel, err := asked.found(id)
		if errors.Is(err, store.ErrNotFound) {
			places = append(places, short(id, 80))
			continue
		} else if err != nil {
			return "", err
		}
		places = append(places, "#"+short(channel.Name, 80))
	}
	return every(places), nil
}

func (asked *question) inviting() (err error) {
	if asked.me, err = asked.web.adminIn(asked.ctx, asked.call); err != nil { // into the workspace team_id names
		return err
	}
	asInvites(asked.call)
	return asAdminInvited(asked.newcomers())
}

func (asked *question) inviteRequest() (err error) {
	one := askedFor{}
	if asked.me, one, err = asked.web.waitingRequest(asked.ctx, asked.call); err != nil {
		return err
	}
	by, err := asked.web.mayLetIn(asked.ctx, asked.me, one)
	if err != nil {
		return err
	}
	asked.to = quoted(one.name)
	if one.Email != "" {
		asked.to = "‘" + one.Email + "’"
	}
	if one.itself {
		asked.add("스스로 참여를 요청했습니다.", "They asked to join themselves.")
	} else {
		by, err := asked.called(80, one.asker)
		if err != nil {
			return err
		}
		asked.add("요청한 사람: %s", "Asked for by: %s", cmpOr(by[0], one.asker.ID))
	}
	switch {
	case by.here:
		asked.add("그동안 이미 들어온 사람이라 새로 초대하지 않습니다.", "They came in since, so nobody new is invited.")
		return nil
	case one.Account != "":
		asked.add("이메일이 없어 초대를 수락하지 않고 바로 들어옵니다.", "They have no email address, so they are in at once, with no invitation to accept.")
	case one.itself:
		asked.add("초대를 수락하지 않고 바로 들어옵니다.", "They are in at once, with no invitation to accept.")
	}
	return asked.comingInto(one.Role, one.Channels, one.Reason)
}

func (asked *question) managers() error {
	people, err := asked.people("user_ids")
	if err != nil {
		return err
	}
	places, err := asked.places("entity_ids")
	asked.to = places
	asked.add("사람: %s", "People: %s", people)
	return err
}

func (asked *question) anyChannels() error {
	// Those the method reads, whatever else the call names: several at once
	// (bulkArchive, bulkDelete, bulkMove) or the one.
	field := "channel_ids"
	if !strings.HasPrefix(asked.call.Method, "admin.conversations.bulk") {
		field = "channel_id"
		asked.call.Args[field] = channelsID(asked.call)
	}
	places, err := asked.places(field)
	if err != nil {
		return err
	}
	asked.to = places
	switch asked.call.Method {
	case "admin.conversations.invite", "admin.conversations.kick":
		people, err := asked.people("user_ids")
		if err != nil {
			return err
		}
		asked.add("사람: %s", "People: %s", people)
	case "admin.conversations.rename":
		asked.add("새 이름: #%s", "New name: #%s", short(arg(asked.call, "name"), 80))
	}
	return nil
}

func (asked *question) erased() error {
	asked.add("안의 메시지가 모든 사람에게서 영구 삭제됩니다.", "Every message in it is deleted for everyone, for good.")
	return asked.anyChannels()
}

func (asked *question) retention() error {
	days, err := number(asked.call, "duration_days", 0)
	if err != nil {
		return slackapi.Refuse("invalid_arguments")
	}
	if days > 0 {
		asked.final = true
		asked.addDays("%d일이 지난 메시지는 영구 삭제됩니다.", "Messages older than %s are deleted for good.", days)
	} else {
		asked.add("메시지를 계속 보존합니다.", "Messages are kept for good.")
	}
	return asked.anyChannels()
}

func (asked *question) wholeWorkspace() error {
	if _, err := asked.web.deleter(asked.ctx, asked.call); err != nil {
		return err
	}
	asked.to = quoted(asked.me.workspace.Name)
	asked.add("메시지와 파일, 앱이 모두 삭제되고 되돌릴 수 없습니다.", "Its messages, files and apps are all deleted, and nothing brings them back.")
	return nil
}

func (asked *question) scoped(app store.App, manifest appdoc.Manifest) {
	asked.to = quoted(app.Name)
	if scopes := askedScopes(manifest); len(scopes) > 0 {
		asked.add("앱이 쓰는 권한: %s", "What it may use: %s", every(scopes))
		asked.administersNot(scopes)
	}
}

// approvesApps refuses whoever doesn't look after the workspace's apps, the
// workspace of the request a call names.
func (asked *question) approvesApps() (err error) {
	asked.me, err = asked.web.appApproverOf(asked.ctx, asked.call)
	return err
}

func (asked *question) appPolicy() error {
	if asked.call.Method != "admin.apps.uninstall" {
		if err := asked.approvesApps(); err != nil {
			return err
		}
	}
	app, manifest, err := asked.policyApp()
	if err != nil {
		return err
	}
	asked.scoped(app, manifest)
	if asked.call.Method == "admin.apps.approve" {
		asked.add("모든 멤버가 이 앱을 설치할 수 있게 됩니다.", "Every member can then install it.")
	}
	return nil
}

func (asked *question) ownApp() error {
	// By the rule its method goes by: nobody is asked for a yes it refuses.
	named := asked.web.app
	switch asked.call.Method {
	case appsRemoveMethod:
		named = asked.web.appLeaving
	case appsManifestDeleteMethod:
		named = asked.web.appDeleting
	case appsTokensRevokeAllMethod:
		named = asked.web.appOverseen
	}
	_, app, manifest, err := named(asked.ctx, asked.call)
	if err != nil {
		return err
	}
	asked.scoped(app, manifest)
	// Whom it is given to is told of the methods that give it, by the field
	// each reads.
	field := map[string]string{appsCollaboratorsAddMethod: "user_id", appsCollaboratorsSetMethod: "users"}[asked.call.Method]
	if field == "" {
		return nil
	}
	people, err := asked.people(field)
	if err == nil && people != "" {
		asked.add("이 앱을 편집하고 앱의 비밀을 볼 수 있게 되는 사람: %s", "Who can then change the app and see its secrets: %s", people)
	}
	return err
}

func (asked *question) dlpRule() error {
	rules, err := asked.me.data.DLPRules(asked.ctx, asked.me.workspace.Org, asked.web.alertsSince())
	if err != nil {
		return err
	}
	at := slices.IndexFunc(rules, func(one store.DLPRule) bool { return one.ID == arg(asked.call, "rule_id") })
	if at < 0 {
		return slackapi.Refuse("rule_not_found")
	}
	asked.to = quoted(rules[at].Name)
	return nil
}

func (asked *question) barrier() error {
	barriers, err := asked.me.data.Barriers(asked.ctx, asked.me.workspace.Org)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(barriers, func(one store.Barrier) bool { return one.ID == arg(asked.call, "barrier_id") })
	if at < 0 {
		return slackapi.Refuse("barrier_not_found")
	}
	group, err := asked.me.data.Usergroup(asked.ctx, asked.me.workspace.Org, barriers[at].Primary)
	if err != nil {
		return err
	}
	asked.to = groupCalled(group)
	asked.add("막아 두었던 사람들이 다시 서로 이야기할 수 있게 됩니다.", "People kept apart can talk with each other again.")
	return nil
}

func (asked *question) anyWorkflows() error {
	ids, err := names(asked.call, "workflow_ids")
	if err != nil {
		return err
	}
	titles := []string{}
	for _, id := range ids {
		one, err := asked.me.data.WorkflowByID(asked.ctx, id)
		if err != nil {
			return found(err, "workflow_not_found")
		}
		titles = append(titles, quoted(one.Title))
	}
	asked.to = every(titles)
	if asked.call.Method == "admin.workflows.unpublish" {
		return nil
	}
	people, err := asked.people("collaborator_ids")
	if err == nil && people != "" {
		asked.add("사람: %s", "People: %s", people)
	}
	return err
}

func (asked *question) hold() error {
	holds, err := asked.me.data.LegalHolds(asked.ctx, asked.me.workspace.Org)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(holds, func(one store.Hold) bool { return one.ID == arg(asked.call, "hold_id") && one.ReleasedAt == 0 })
	if at < 0 {
		return slackapi.Refuse("hold_not_found")
	}
	asked.to = quoted(holds[at].Name)
	asked.add("이 보존으로만 남아 있던 삭제된 메시지가 영구 삭제됩니다.", "The deleted messages it alone kept go for good.")
	return nil
}

func (asked *question) discovery() error {
	people, err := asked.people("users")
	if err != nil {
		return err
	}
	places, err := asked.places("channels")
	if err != nil {
		return err
	}
	if people != "" {
		asked.add("이 사람들이 있는 모든 대화: %s", "Every conversation these people are in: %s", people)
	}
	if places != "" {
		asked.add("채널: %s", "Channels: %s", places)
	}
	asked.add("비공개 채널과 다이렉트 메시지도 들어갑니다.", "Private channels and direct messages are in it too.")
	return nil
}

func (asked *question) exported() error {
	asked.to = quoted(asked.me.workspace.Name)
	asked.add("공개 채널의 모든 메시지를 받는 링크를 만듭니다.", "It makes a link to every message of the public channels.")
	return nil
}
