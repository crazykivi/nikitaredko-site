import { reactive, ref } from 'vue'

export interface PetPhysicsBounds {
  left: number
  right: number
  top: number
  floor: number
}

const GRAVITY = 1380
const AIR_DRAG = 0.105
const WALL_RESTITUTION = 0.76
const FLOOR_RESTITUTION = 0.68
const MAX_SPEED = 1750
const REST_SPEED = 34

const clamp = (value: number, min: number, max: number) => Math.min(max, Math.max(min, value))

/**
 * Lightweight, frame-rate independent 2D arcade physics for the desktop pet.
 * Coordinates are viewport pixels; positive Y points down.
 */
export function usePetBody() {
  const position = reactive({ x: 0, y: 0 })
  const velocity = reactive({ x: 0, y: 0 })
  const rotation = ref(0)
  const squash = ref(0)
  const airborne = ref(false)
  const active = ref(false)
  const impact = ref(0)

  let squashVelocity = 0
  let onImpact: ((strength: number) => void) | undefined
  let onLand: (() => void) | undefined

  function setPosition(x: number, y: number) {
    position.x = x
    position.y = y
    velocity.x = 0
    velocity.y = 0
    rotation.value = 0
    squash.value = 0
    squashVelocity = 0
    airborne.value = false
    active.value = false
  }

  function setCallbacks(callbacks: {
    impact?: (strength: number) => void
    land?: () => void
  }) {
    onImpact = callbacks.impact
    onLand = callbacks.land
  }

  function launch(vx: number, vy: number) {
    velocity.x = clamp(vx, -MAX_SPEED, MAX_SPEED)
    velocity.y = clamp(vy, -MAX_SPEED, MAX_SPEED)
    active.value = true
    airborne.value = true
  }

  function stop() {
    active.value = false
    airborne.value = false
    velocity.x = 0
    velocity.y = 0
    rotation.value = 0
  }

  function hit(strength: number, _now: number) {
    impact.value = strength
    squashVelocity += clamp(strength / 190, 0.8, 7.5)
    onImpact?.(strength)
  }

  function stepSquash(dt: number) {
    const stiffness = 118
    const damping = 13.5
    squashVelocity += (-squash.value * stiffness - squashVelocity * damping) * dt
    squash.value = clamp(squash.value + squashVelocity * dt, -0.48, 1.35)
    if (Math.abs(squash.value) < 0.003 && Math.abs(squashVelocity) < 0.025) {
      squash.value = 0
      squashVelocity = 0
    }
  }

  function step(deltaSeconds: number, bounds: PetPhysicsBounds, now: number) {
    const dt = Math.min(Math.max(deltaSeconds, 0), 0.032)
    if (dt === 0) return
    stepSquash(dt)
    if (!active.value) return

    velocity.y += GRAVITY * dt
    const drag = Math.max(0, 1 - AIR_DRAG * dt)
    velocity.x *= drag
    velocity.y *= Math.max(0, 1 - AIR_DRAG * 0.22 * dt)
    position.x += velocity.x * dt
    position.y += velocity.y * dt

    let strongestImpact = 0

    if (position.x < bounds.left) {
      position.x = bounds.left
      strongestImpact = Math.abs(velocity.x)
      velocity.x = Math.abs(velocity.x) * WALL_RESTITUTION
      velocity.y *= 0.94
    } else if (position.x > bounds.right) {
      position.x = bounds.right
      strongestImpact = Math.abs(velocity.x)
      velocity.x = -Math.abs(velocity.x) * WALL_RESTITUTION
      velocity.y *= 0.94
    }

    if (position.y < bounds.top) {
      position.y = bounds.top
      strongestImpact = Math.max(strongestImpact, Math.abs(velocity.y))
      velocity.y = Math.abs(velocity.y) * WALL_RESTITUTION
    }

    if (position.y > bounds.floor) {
      position.y = bounds.floor
      const floorImpact = Math.abs(velocity.y)
      strongestImpact = Math.max(strongestImpact, floorImpact)
      if (floorImpact > 72) {
        velocity.y = -floorImpact * FLOOR_RESTITUTION
        velocity.x *= 0.9
      } else {
        velocity.y = 0
        velocity.x *= 0.86
      }
    }

    if (strongestImpact > 105) hit(strongestImpact, now)

    const speed = Math.hypot(velocity.x, velocity.y)
    if (speed > 65) {
      const target = Math.atan2(velocity.y, velocity.x) * 180 / Math.PI
      rotation.value += (target - rotation.value) * Math.min(1, dt * 10)
    }

    if (position.y >= bounds.floor - 0.5 && speed < REST_SPEED) {
      stop()
      onLand?.()
    }
  }

  return { position, velocity, rotation, squash, airborne, active, impact, setPosition, setCallbacks, launch, stop, step }
}
