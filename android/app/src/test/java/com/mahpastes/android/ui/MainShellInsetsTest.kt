package com.mahpastes.android.ui

import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import org.junit.Assert.assertEquals
import org.junit.Test

class MainShellInsetsTest {
    @Test
    fun outerShellNeverConsumesTopStatusBarInsets() {
        val density = Density(1f)
        val outerInsets = outerShellContentWindowInsets()
        assertEquals(0, outerInsets.getTop(density))
        assertEquals(0, outerInsets.getBottom(density))
        assertEquals(0, outerInsets.getLeft(density, LayoutDirection.Ltr))
        assertEquals(0, outerInsets.getRight(density, LayoutDirection.Ltr))

        val simulatedScaffoldPadding = PaddingValues(top = 36.dp, bottom = 84.dp)

        val visibleBarPadding = consumedShellPadding(simulatedScaffoldPadding, showBottomBar = true)
        assertEquals(0.dp, visibleBarPadding.calculateTopPadding())
        assertEquals(84.dp, visibleBarPadding.calculateBottomPadding())

        val hiddenBarPadding = consumedShellPadding(simulatedScaffoldPadding, showBottomBar = false)
        assertEquals(0.dp, hiddenBarPadding.calculateTopPadding())
        assertEquals(0.dp, hiddenBarPadding.calculateBottomPadding())
    }
}
