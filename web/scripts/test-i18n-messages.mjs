import assert from "node:assert/strict"

import arEG from "../lib/i18n/messages/ar-EG.ts"
import enUS from "../lib/i18n/messages/en-US.ts"
import zhCN from "../lib/i18n/messages/zh-CN.ts"
import zhTW from "../lib/i18n/messages/zh-TW.ts"

function flatten(value, prefix = "") {
  return Object.entries(value).flatMap(([key, item]) =>
    typeof item === "object"
      ? flatten(item, `${prefix}${key}.`)
      : [[`${prefix}${key}`, item]]
  )
}

const placeholders = (text) => (text.match(/\{\w+\}/g) ?? []).sort()
const english = new Map(flatten(enUS))

for (const [locale, source] of Object.entries({
  "ar-EG": arEG,
  "zh-CN": zhCN,
  "zh-TW": zhTW,
})) {
  const messages = new Map(flatten(source))
  assert.deepEqual(
    [...messages.keys()].sort(),
    [...english.keys()].sort(),
    `${locale} keys should match en-US`
  )
  for (const [key, text] of messages) {
    assert.notEqual(text.trim(), "", `${locale} ${key} should not be empty`)
    assert.deepEqual(
      placeholders(text),
      placeholders(english.get(key)),
      `${locale} ${key} placeholders should match en-US`
    )
  }
}
