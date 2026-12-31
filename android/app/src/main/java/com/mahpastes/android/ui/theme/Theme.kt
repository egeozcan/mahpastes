package com.mahpastes.android.ui.theme

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Typography
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.ReadOnlyComposable
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.sp

val Stone50 = Color(0xFFFAFAF9)
val Stone100 = Color(0xFFF5F5F4)
val Stone200 = Color(0xFFE7E5E4)
val Stone300 = Color(0xFFD6D3D1)
val Stone400 = Color(0xFFA8A29E)
val Stone500 = Color(0xFF78716C)
val Stone600 = Color(0xFF57534E)
val Stone700 = Color(0xFF44403C)
val Stone800 = Color(0xFF292524)
val Stone900 = Color(0xFF1C1917)
val Stone950 = Color(0xFF141210)

val Emerald500 = Color(0xFF10B981)
val Emerald700 = Color(0xFF047857)
val Emerald300 = Color(0xFF34D399)
val Amber500 = Color(0xFFF59E0B)
val Amber300 = Color(0xFFFCD34D)
val Amber700 = Color(0xFFB45309)
val Sky500 = Color(0xFF0EA5E9)
val Sky700 = Color(0xFF0369A1)
val Sky300 = Color(0xFF38BDF8)
val Red600 = Color(0xFFDC2626)

data class TagColorOption(
    val hex: String,
    val name: String,
)

val TagColorOptions = listOf(
    TagColorOption("#78716C", "Stone"),
    TagColorOption("#EF4444", "Red"),
    TagColorOption("#F97316", "Orange"),
    TagColorOption("#F59E0B", "Amber"),
    TagColorOption("#10B981", "Emerald"),
    TagColorOption("#06B6D4", "Cyan"),
    TagColorOption("#3B82F6", "Blue"),
    TagColorOption("#6366F1", "Indigo"),
    TagColorOption("#8B5CF6", "Violet"),
    TagColorOption("#EC4899", "Pink"),
)

val TagColorPalette = TagColorOptions.map { it.hex }

fun parseHexColor(hex: String?, fallback: Color = Stone500): Color {
    if (hex.isNullOrBlank()) return fallback
    return runCatching {
        Color(android.graphics.Color.parseColor(hex.trim()))
    }.getOrDefault(fallback)
}

@Immutable
data class MahpastesExtendedColors(
    val warningContainer: Color,
    val warningBorder: Color,
    val onWarningContainer: Color,
    val successContainer: Color,
    val successBorder: Color,
    val successText: Color,
    val infoContainer: Color,
    val infoBorder: Color,
    val infoText: Color,
    val destructiveContainer: Color,
    val onDestructive: Color,
    val codeSurface: Color,
)

private val LightExtendedColors = MahpastesExtendedColors(
    warningContainer = Color(0xFFFFFBEB),
    warningBorder = Color(0xFFFDE68A),
    onWarningContainer = Color(0xFF92400E),
    successContainer = Color(0xFFECFDF5),
    successBorder = Color(0xFFA7F3D0),
    successText = Emerald700,
    infoContainer = Color(0xFFF0F9FF),
    infoBorder = Color(0xFFBAE6FD),
    infoText = Sky700,
    destructiveContainer = Red600,
    onDestructive = Color.White,
    codeSurface = Color(0xFFF5F5F4),
)

private val DarkExtendedColors = MahpastesExtendedColors(
    warningContainer = Color(0xFF2D210B),
    warningBorder = Color(0xFF78350F),
    onWarningContainer = Amber300,
    successContainer = Color(0xFF0A2A1E),
    successBorder = Color(0xFF065F46),
    successText = Emerald300,
    infoContainer = Color(0xFF0C2338),
    infoBorder = Color(0xFF075985),
    infoText = Sky300,
    destructiveContainer = Red600,
    onDestructive = Color.White,
    codeSurface = Color(0xFF1F1C1A),
)

val LocalMahpastesColors = staticCompositionLocalOf { LightExtendedColors }

private val LightColors = lightColorScheme(
    primary = Stone800,
    onPrimary = Color.White,
    primaryContainer = Stone200,
    onPrimaryContainer = Stone900,
    secondary = Stone600,
    onSecondary = Color.White,
    secondaryContainer = Stone100,
    onSecondaryContainer = Stone800,
    tertiary = Emerald700,
    onTertiary = Color.White,
    background = Stone50,
    onBackground = Stone900,
    surface = Color.White,
    onSurface = Stone900,
    surfaceVariant = Stone100,
    onSurfaceVariant = Stone600,
    surfaceContainerLowest = Color.White,
    surfaceContainerLow = Stone50,
    surfaceContainer = Stone100,
    surfaceContainerHigh = Stone100,
    surfaceContainerHighest = Stone200,
    outline = Stone200,
    outlineVariant = Stone200,
    error = Red600,
    onError = Color.White,
)

private val DarkColors = darkColorScheme(
    primary = Stone100,
    onPrimary = Stone900,
    primaryContainer = Stone700,
    onPrimaryContainer = Stone50,
    secondary = Stone300,
    onSecondary = Stone900,
    secondaryContainer = Stone800,
    onSecondaryContainer = Stone100,
    tertiary = Emerald300,
    onTertiary = Stone950,
    background = Stone950,
    onBackground = Stone100,
    surface = Stone900,
    onSurface = Stone100,
    surfaceVariant = Stone800,
    onSurfaceVariant = Stone400,
    surfaceContainerLowest = Stone950,
    surfaceContainerLow = Stone900,
    surfaceContainer = Stone800,
    surfaceContainerHigh = Stone800,
    surfaceContainerHighest = Stone700,
    outline = Stone700,
    outlineVariant = Stone800,
    error = Color(0xFFF87171),
    onError = Stone950,
)

private val MahpastesTypography = Typography(
    titleLarge = TextStyle(
        fontFamily = FontFamily.SansSerif,
        fontWeight = FontWeight.SemiBold,
        fontSize = 20.sp,
        lineHeight = 26.sp,
        letterSpacing = (-0.2).sp,
    ),
    titleMedium = TextStyle(
        fontFamily = FontFamily.SansSerif,
        fontWeight = FontWeight.SemiBold,
        fontSize = 16.sp,
        lineHeight = 22.sp,
    ),
    titleSmall = TextStyle(
        fontFamily = FontFamily.SansSerif,
        fontWeight = FontWeight.Medium,
        fontSize = 14.sp,
        lineHeight = 20.sp,
    ),
    bodyMedium = TextStyle(
        fontFamily = FontFamily.SansSerif,
        fontWeight = FontWeight.Normal,
        fontSize = 14.sp,
        lineHeight = 20.sp,
    ),
    bodySmall = TextStyle(
        fontFamily = FontFamily.SansSerif,
        fontWeight = FontWeight.Normal,
        fontSize = 12.sp,
        lineHeight = 17.sp,
    ),
    labelMedium = TextStyle(
        fontFamily = FontFamily.Monospace,
        fontWeight = FontWeight.Medium,
        fontSize = 11.sp,
        lineHeight = 16.sp,
        letterSpacing = 0.5.sp,
    ),
    labelSmall = TextStyle(
        fontFamily = FontFamily.Monospace,
        fontWeight = FontWeight.Medium,
        fontSize = 11.sp,
        lineHeight = 14.sp,
        letterSpacing = 0.2.sp,
    ),
)

object MahpastesThemeTokens {
    val colors: MahpastesExtendedColors
        @Composable
        @ReadOnlyComposable
        get() = LocalMahpastesColors.current
}

@Composable
fun MahpastesTheme(
    darkTheme: Boolean = isSystemInDarkTheme(),
    content: @Composable () -> Unit,
) {
    val extended = if (darkTheme) DarkExtendedColors else LightExtendedColors
    CompositionLocalProvider(LocalMahpastesColors provides extended) {
        MaterialTheme(
            colorScheme = if (darkTheme) DarkColors else LightColors,
            typography = MahpastesTypography,
            content = content,
        )
    }
}
