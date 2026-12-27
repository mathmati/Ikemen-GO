//go:build js

package main

import (
	"fmt"
	"strings"

	mgl "github.com/go-gl/mathgl/mgl32"
)

// A depth-only framebuffer is enough for one orthographic light. Leave point
// and spot lights unshadowed so they need no cube map arrays or extra passes.
func (r *Renderer_WebGL2) initShadowMap() {
	// The shader infers skinning from joint weights. WebGL defaults the
	// fourth component to 1, so seed the unskinned values before the first draw.
	glBindVertexArray(r.modelVAO)
	r.ReleaseModelPipeline()
	glBindVertexArray(0)

	r.shadowTexture = glGenTexture()
	glBindTexture(gl_TEXTURE_2D, r.shadowTexture)
	glTexParameteri(gl_TEXTURE_2D, gl_TEXTURE_MIN_FILTER, gl_NEAREST)
	glTexParameteri(gl_TEXTURE_2D, gl_TEXTURE_MAG_FILTER, gl_NEAREST)
	glTexParameteri(gl_TEXTURE_2D, gl_TEXTURE_WRAP_S, gl_CLAMP_TO_EDGE)
	glTexParameteri(gl_TEXTURE_2D, gl_TEXTURE_WRAP_T, gl_CLAMP_TO_EDGE)
	glTexImage2D(gl_TEXTURE_2D, 0, gl_DEPTH_COMPONENT16, r.shadowSize, r.shadowSize, gl_DEPTH_COMPONENT, gl_UNSIGNED_SHORT, nil)
	glBindTexture(gl_TEXTURE_2D, 0)

	r.shadowFBO = glGenFramebuffer()
	glBindFramebuffer(gl_FRAMEBUFFER, r.shadowFBO)
	glFramebufferTexture2D(gl_FRAMEBUFFER, gl_DEPTH_ATTACHMENT, gl_TEXTURE_2D, r.shadowTexture, 0)
	glCtx.Call("drawBuffers", []any{gl_NONE})
	glCtx.Call("readBuffer", gl_NONE)
	if status := glCheckFramebufferStatus(gl_FRAMEBUFFER); status != gl_FRAMEBUFFER_COMPLETE {
		LogMessage("Directional depth target unavailable: 0x%x", status)
		glDeleteFramebuffer(r.shadowFBO)
		glDeleteTexture(r.shadowTexture)
		r.shadowFBO, r.shadowTexture = 0, 0
	}
	glBindFramebuffer(gl_FRAMEBUFFER, 0)
}

func (r *Renderer_WebGL2) bindShadowDepth(texture uint32) {
	unit := r.modelShader.textures["shadowDepth"]
	glActiveTexture(uint32(gl_TEXTURE0 + unit))
	glBindTexture(gl_TEXTURE_2D, texture)
	r.SetModelUniformI("shadowDepth", unit)
	r.SetActiveTexture0()
}

func (r *Renderer_WebGL2) prepareShadowMapPipeline(bufferIndex uint32) {
	r.shadowLight, r.drawLight = -1, -1
	r.ChangeProgram(r.modelShader.program)
	glBindVertexArray(r.modelVAO)
	glBindBuffer(gl_ARRAY_BUFFER, r.modelVertexBuffer[bufferIndex])
	glBindBuffer(gl_ELEMENT_ARRAY_BUFFER, r.modelIndexBuffer[bufferIndex])
	// WebGL disallows sampling an attached texture even on an untaken branch.
	r.bindShadowDepth(0)
	for _, name := range []string{"lambertianEnvSampler", "GGXEnvSampler"} {
		r.SetModelUniformI(name, r.modelShader.textures[name])
	}
	glBindFramebuffer(gl_FRAMEBUFFER, r.shadowFBO)
	glViewport(0, 0, r.shadowSize, r.shadowSize)
	r.DisableScissor()
	r.SetDepthTest(true)
	r.SetDepthMask(true)
	glClear(gl_DEPTH_BUFFER_BIT)
	r.SetModelUniformI("depthPass", 1)
	r.SetModelUniformF("meshOutline", 0)
	ident := mgl.Ident4()
	r.SetModelUniformMatrix("view", ident[:])
}

func (r *Renderer_WebGL2) setShadowMapPipeline(doubleSided, invertFrontFace, useUV, useNormal, useTangent, useVertColor, useJoint0, useJoint1 bool, numVertices, vertAttrOffset uint32) {
	if r.shadowLight < 0 {
		return
	}
	r.SetModelPipeline(r.blendEquation, r.blendSrc, r.blendDst, true, true, doubleSided, invertFrontFace, useUV, useNormal, useTangent, useVertColor, useJoint0, useJoint1, false, numVertices, vertAttrOffset)
	r.DisableBlending()
	r.SetModelUniformI("numJoints", 0)
}

func (r *Renderer_WebGL2) ReleaseShadowPipeline() {
	r.SetModelUniformI("depthPass", 0)
	r.ReleaseModelPipeline()
	glBindFramebuffer(gl_FRAMEBUFFER, r.fbo)
	glViewport(0, 0, sys.scrrect[2], sys.scrrect[3])
}

func (r *Renderer_WebGL2) RenderShadowMapElements(mode PrimitiveMode, count, offset int) {
	if r.shadowLight >= 0 && r.drawLight == r.shadowLight {
		r.RenderElements(mode, count, offset)
	}
}

func (r *Renderer_WebGL2) SetShadowMapUniformI(name string, val int) {
	switch name {
	case "lightIndex":
		r.drawLight = val
	case "layerOffset": // No layered texture.
	default:
		if strings.HasPrefix(name, "lights[") {
			// Model.drawShadow uses 1 for a directional depth pass.
			if val == 1 && r.shadowLight < 0 {
				var idx int
				if _, err := fmt.Sscanf(name, "lights[%d].type", &idx); err == nil && idx >= 0 && idx < len(r.lightProjection) {
					r.shadowLight = idx
					r.SetModelUniformMatrix("projection", r.lightProjection[idx][:])
				}
			}
			return
		}
		r.SetModelUniformI(name, val)
	}
}

func (r *Renderer_WebGL2) SetShadowMapUniformMatrix(name string, value []float32) {
	if name == "model" {
		r.SetModelUniformMatrix(name, value)
		return
	}
	// The engine reserves six faces per light. A directional light uses face zero.
	var face int
	if _, err := fmt.Sscanf(name, "lightMatrices[%d]", &face); err == nil && face >= 0 && face%6 == 0 && face/6 < len(r.lightProjection) {
		copy(r.lightProjection[face/6][:], value)
	}
}

func (r *Renderer_WebGL2) SetShadowMapUniformF(name string, values ...float32) {
	if !strings.HasPrefix(name, "lights[") {
		r.SetModelUniformF(name, values...)
	}
}

func (r *Renderer_WebGL2) SetShadowMapUniformFv(name string, values []float32) {
	r.SetModelUniformFv(name, values)
}

func (r *Renderer_WebGL2) SetShadowMapUniformMatrix3(name string, value []float32) {
	r.SetModelUniformMatrix3(name, value)
}

func (r *Renderer_WebGL2) SetShadowMapTexture(name string, tex Texture) { r.SetModelTexture(name, tex) }

func (r *Renderer_WebGL2) SetShadowFrameTexture(i uint32) {}

func (r *Renderer_WebGL2) SetShadowFrameCubeTexture(i uint32) {}
