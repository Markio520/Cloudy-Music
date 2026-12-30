package com.markio520.cloudymusic.ui.components

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.unit.dp
import com.markio520.cloudymusic.ui.theme.CloudyTheme
import com.markio520.cloudymusic.ui.theme.CloudyType

/*
 * Small pieces of the settings-type pages: a bottom sheet with one grouped card, single-choice rows
 * (only the current item carries a check), switch rows and labelled form fields.
 */

/** Sheet with an 18sp title, an optional line below it and grouped rows. */
@Composable
internal fun GroupSheet(
    title: String,
    onDismiss: () -> Unit,
    subtitle: String? = null,
    content: @Composable ColumnScope.() -> Unit,
) {
    val c = CloudyTheme.colors
    CloudySheet(onDismiss = onDismiss) {
        Column(Modifier.fillMaxWidth().verticalScroll(rememberScrollState()).padding(top = 10.dp, bottom = 20.dp)) {
            Text(
                title, Modifier.padding(horizontal = 20.dp),
                fontSize = CloudyType.DialogTitle, fontWeight = FontWeight.Bold, color = c.inkPrimary,
            )
            if (!subtitle.isNullOrBlank()) {
                Text(
                    subtitle, Modifier.padding(start = 20.dp, end = 20.dp, top = 2.dp),
                    style = MaterialTheme.typography.bodyMedium, color = c.inkSecondary,
                )
            }
            Column(Modifier.padding(top = 12.dp), verticalArrangement = Arrangement.spacedBy(12.dp), content = content)
        }
    }
}

@Composable
internal fun ChoiceItemRow(label: String, selected: Boolean, divider: Boolean, onClick: () -> Unit) {
    val c = CloudyTheme.colors
    GroupRow(
        title = label,
        modifier = Modifier.semantics { this.selected = selected },
        titleColor = if (selected) c.accentInk else c.inkPrimary,
        divider = divider,
        chevron = false,
        onClick = onClick,
        trailing = if (selected) {
            { Icon(CloudyIcons.Check, contentDescription = null, tint = c.accentInk, modifier = Modifier.size(18.dp)) }
        } else null,
    )
}

/** Single choice: tapping a row picks it and closes the sheet. */
@Composable
internal fun <T> ChoiceSheet(
    title: String,
    options: List<Pair<T, String>>,
    selected: T,
    onPick: (T) -> Unit,
    onDismiss: () -> Unit,
) {
    GroupSheet(title, onDismiss) {
        GroupCard {
            options.forEachIndexed { index, (value, label) ->
                ChoiceItemRow(label, value == selected, divider = index > 0) {
                    onDismiss()
                    onPick(value)
                }
            }
        }
    }
}

/** The whole row is the switch, so it has one accessible control. */
@Composable
internal fun GroupSwitchRow(
    title: String,
    checked: Boolean,
    onCheckedChange: (Boolean) -> Unit,
    subtitle: String? = null,
    divider: Boolean = false,
    enabled: Boolean = true,
) {
    GroupRow(
        title = title,
        subtitle = subtitle,
        divider = divider,
        enabled = enabled,
        modifier = Modifier.toggleable(
            value = checked, enabled = enabled, role = Role.Switch,
            onValueChange = withSwitchFeedback(onCheckedChange),
        ),
        trailing = { CloudySwitch(checked = checked, onCheckedChange = null) },
    )
}

/** A form field whose small heading stays visible when the field already holds a value. */
@Composable
internal fun LabeledField(
    label: String,
    value: String,
    onValueChange: (String) -> Unit,
    placeholder: String,
    suffix: String? = null,
    visualTransformation: VisualTransformation = VisualTransformation.None,
    keyboardOptions: KeyboardOptions = KeyboardOptions.Default,
    keyboardActions: KeyboardActions = KeyboardActions.Default,
) {
    val c = CloudyTheme.colors
    Column(Modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(4.dp)) {
        Text(label, Modifier.padding(start = 4.dp), fontSize = CloudyType.Secondary, color = c.inkSecondary)
        Box(contentAlignment = Alignment.CenterEnd) {
            CloudyTextField(
                value = value, onValueChange = onValueChange, placeholder = placeholder,
                visualTransformation = visualTransformation, keyboardOptions = keyboardOptions,
                keyboardActions = keyboardActions,
            )
            if (suffix != null) Text(suffix, Modifier.padding(end = 16.dp), fontSize = CloudyType.Value, color = c.inkSecondary)
        }
    }
}
