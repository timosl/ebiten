// Copyright 2026 The Ebitengine Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

//go:build linux && sailfish

package opengl

import (
	"github.com/hajimehoshi/ebiten/v2/internal/graphicsdriver"
	"github.com/hajimehoshi/ebiten/v2/internal/graphicsdriver/opengl/gl"
)

// hostStateTakenOver reports whether TakeOverHostState has run once, which
// was a full Reset. Rendering thread only.
var hostStateTakenOver bool

// TakeOverHostState prepares the context for a frame after a host that shares
// it drew with it (Qt Quick's scene graph). It runs before every frame
// but the first, which creates the driver.
//
// Unlike Reset, it keeps Ebitengine's own objects (the vertex array, the
// vertex and index buffers, the uniform locations): the host only changes
// bindings and capabilities, which a Qt host restores to their defaults
// (QQuickWindow::resetOpenGLState) and never deletes Ebitengine's objects. It
// forgets every cached binding, re-reads GL_FRAMEBUFFER_BINDING as the screen
// framebuffer (the host may have recreated its FBO), and binds the vertex array
// and its buffers again: resetOpenGLState unbinds GL_ELEMENT_ARRAY_BUFFER, which
// detaches it from whichever vertex array is bound at that moment, and may
// reset the attribute pointers of that vertex array too.
func (g *Graphics) TakeOverHostState() error {
	if !hostStateTakenOver {
		// The second frame (the first one creates the driver, and Initialize
		// loads the GL functions and reads the state): one full Reset, which
		// makes the vertex array and its buffers anew.
		if err := g.Reset(); err != nil {
			return err
		}
		hostStateTakenOver = true
		return nil
	}

	c := &g.context
	c.lastTexture = 0
	c.lastRenderbuffer = 0
	c.lastFramebuffer = invalidFramebuffer
	c.lastViewportWidth = 0
	c.lastViewportHeight = 0
	c.lastBlend = graphicsdriver.Blend{}
	c.ctx.Enable(gl.BLEND)
	c.ctx.Enable(gl.SCISSOR_TEST)
	c.blend(graphicsdriver.BlendSourceOver)
	c.screenFramebuffer = framebufferNative(c.ctx.GetInteger(gl.FRAMEBUFFER_BINDING))

	// The next useProgram calls glUseProgram and glActiveTexture again and
	// uploads the uniforms anew.
	s := &g.state
	s.lastProgram = 0
	c.ctx.UseProgram(0)

	if s.vertexArray != 0 {
		c.ctx.BindVertexArray(s.vertexArray)
		c.ctx.BindBuffer(gl.ARRAY_BUFFER, uint32(s.arrayBuffer))
		c.ctx.BindBuffer(gl.ELEMENT_ARRAY_BUFFER, uint32(s.elementArrayBuffer))
		if s.arrayBuffer != 0 {
			theArrayBufferLayout.enable(c)
		}
	}
	return nil
}
