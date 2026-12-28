package com.markio520.cloudymusic.ui

import java.util.regex.Pattern

// One extended grapheme, including accents, variation selectors and joined emoji.
internal val displayCharacter: Pattern = Pattern.compile("\\X")

internal fun avatarInitial(name: String, uppercase: Boolean = false): String {
    val characters = displayCharacter.matcher(name.trim())
    if (!characters.find()) return ""
    val first = characters.group()
    if (!uppercase) return first
    // An uppercase expansion such as ß → SS can overflow a one-character disc.
    val upper = first.uppercase()
    return if (upper == first || characters.reset(upper).matches()) upper else first
}
