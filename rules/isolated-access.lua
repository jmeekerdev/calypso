-- Isolated applications see only what they need to play sound, to record it if they may, and to show a shared screen or cameras.
-- PipeWire itself then refuses to connect them with anything that they do not see.

lutils = require ("linking-utils")
log = Log.open_topic ("s-client")

-- Each permission allows one kind of node, which may be connected with one kind of target.
local KINDS = {
  ["pipewire.sec.playback"] = { "Stream/Output/Audio", "^Audio/Sink" },
  ["pipewire.sec.microphone"] = { "Stream/Input/Audio", "^Audio/Source" },
  ["pipewire.sec.screens"] = { "Stream/Input/Video", "^Stream/Output/Video$" },
  ["pipewire.sec.cameras"] = { "Stream/Input/Video", "^Video/Source" },
}

-- Questions about microphones, by application. Whoever has started one answers with "yes" or "no". Isolated clients cannot see this.
local questions = ImplMetadata ("calypso")

-- What is known about each running application: "yes", "no" or "asking".
local answers = {}

-- What each isolated client may do, by its ID. Without rights, it cannot have nodes before it is in here.
local isolated = {}

-- The clients of nodes, by the ID of the node.
local owners = {}

local function isIsolated (client)
  return client:get_property ("pipewire.access") == "isolated"
end

-- Screens are named by the numbers of their nodes, and "ask" stands for a question that comes with the first recording.
local function allowedKinds (client)
  local allowed = {}
  for permission, kind in pairs (KINDS) do
    local value = client:get_property (permission)
    local instance = client:get_property ("pipewire.sec.instance-id")
    if value and not (value == "ask" and answers [instance] == "no") then
      allowed [kind [1]] = {
        target = kind [2],
        screens = permission == "pipewire.sec.screens" and "," .. value .. "," or nil,
        asks = value == "ask" and instance or nil,
      }
    end
  end
  return allowed
end

local function mayReach (kind, node)
  local class = node.properties ["media.class"] or ""
  return class:find (kind.target) and not isolated [tonumber (node.properties ["client.id"])]
    and (not kind.screens or kind.screens:find ("," .. node ["bound-id"] .. ",", 1, true))
end

local manager = PermissionManager ()
manager:set_default_permissions (Perm.NONE)
manager:set_core_permissions (Perm.RX)

-- Other factories create devices and links with the rights of PipeWire.
manager:add_interest_match_simple (Perm.RX, Interest {
  type = "factory",
  Constraint { "factory.name", "=", "client-node" },
})

-- It tells which devices are the default.
manager:add_interest_match_simple (Perm.RX, Interest {
  type = "metadata",
  Constraint { "metadata.name", "=", "default" },
})

manager:add_interest_match (function (_, client, object)
  return object ["bound-id"] == client ["bound-id"] and Perm.RX or Perm.NONE
end, Interest { type = "client" })

manager:add_interest_match (function (_, client, node)
  owners [node ["bound-id"]] = tonumber (node.properties ["client.id"])
  if tonumber (node.properties ["client.id"]) == client ["bound-id"] then
    return Perm.RX | Perm.W
  end
  for _, kind in pairs (allowedKinds (client)) do
    if mayReach (kind, node) then
      return Perm.RX
    end
  end
  return Perm.NONE
end, Interest { type = "node" })

-- Programs for PulseAudio wait until they see where their own streams lead.
manager:add_interest_match (function (_, client, link)
  for _, name in ipairs { "link.output.node", "link.input.node" } do
    if owners [tonumber (link.properties [name])] == client ["bound-id"] then
      return Perm.R
    end
  end
  return Perm.NONE
end, Interest { type = "link" })

SimpleEventHook {
  name = "client/find-isolated-access",
  before = { "client/find-config-access", "client/find-default-access", "client/apply-access" },
  interests = {
    EventInterest {
      Constraint { "event.type", "=", "select-access" },
    },
  },
  execute = function (event)
    local client = event:get_subject ()
    -- PipeWire gives the numbers of clients that have ended to others.
    isolated [client ["bound-id"]] = nil
    if not isIsolated (client) then
      return
    end
    isolated [client ["bound-id"]] = allowedKinds (client)
    -- The manager learns about new clients too late, and programs for PulseAudio fail if they do not see themselves at once.
    client:update_permissions { [client ["bound-id"]] = Perm.RX }
    event:set_data ("effective-access", "isolated")
    event:set_data ("permission-manager", manager)
  end
}:register ()

local function kindsOf (node)
  return isolated [tonumber (node.properties ["client.id"])]
end

local function refuse (event, node, message)
  log:notice (node, message)
  lutils.sendClientError (event, node, -13, message)
  node:request_destroy ()
  event:stop_processing ()
end

-- A question is open until somebody answers it. Until then, the application records nothing.
local function answerFor (instance)
  if not answers [instance] then
    answers [instance] = "asking"
    questions:set (0, instance, "Spa:String", "asking")
  end
  return answers [instance]
end

questions:connect ("changed", function (_, _, instance, _, answer)
  if answers [instance] == "asking" and (answer == "yes" or answer == "no") then
    answers [instance] = answer
    manager:update_permissions ()
    -- Streams that wait for the answer are connected or refused now.
    Plugin.find ("standard-event-source"):call ("schedule-rescan", "linking")
  end
end)

-- Without a session item, nothing is ever connected with a node, and it cannot become the default either.
SimpleEventHook {
  name = "node/refuse-isolated",
  before = "node/create-item",
  interests = {
    EventInterest {
      Constraint { "event.type", "=", "node-added" },
    },
  },
  execute = function (event)
    local node = event:get_subject ()
    local kinds = kindsOf (node)
    if kinds and not kinds [node.properties ["media.class"] or ""] then
      refuse (event, node, "not allowed for this application")
    end
  end
}:register ()

-- A stream can wish for a target, such as what a speaker plays or the stream of another program.
SimpleEventHook {
  name = "linking/refuse-isolated",
  after = { "linking/find-defined-target", "linking/find-filter-target", "linking/find-media-role-target",
            "linking/find-media-role-sink-target", "linking/find-default-target", "linking/find-best-target" },
  before = "linking/prepare-link",
  interests = {
    EventInterest {
      Constraint { "event.type", "=", "select-target" },
    },
  },
  execute = function (event)
    local target = event:get_data ("target")
    local node = event:get_subject ():get_associated_proxy ("node")
    local kinds = kindsOf (node)
    if not kinds or not target then
      return
    end
    local wanted = kinds [node.properties ["media.class"] or ""]
    local other = target:get_associated_proxy ("node")
    if not wanted or not mayReach (wanted, other) then
      refuse (event, node, "not allowed to connect with " .. (other.properties ["media.class"] or "this"))
      return
    end
    local answer = wanted.asks and answerFor (wanted.asks) or "yes"
    if answer == "asking" then
      event:stop_processing ()
    elseif answer ~= "yes" then
      refuse (event, node, "the user does not allow the microphone")
    end
  end
}:register ()

questions:activate (Features.ALL, function (_, e)
  if e then
    log:warning ("cannot ask about microphones: " .. tostring (e))
  end
end)

manager:activate (Features.ALL, function (_, e)
  if e then
    log:warning ("cannot find out what isolated applications may see: " .. tostring (e))
  end
end)
