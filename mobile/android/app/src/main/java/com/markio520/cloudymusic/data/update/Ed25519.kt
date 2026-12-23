package com.markio520.cloudymusic.data.update

import java.math.BigInteger
import java.security.MessageDigest

/**
 * Ed25519 signature verification (RFC 8032 §5.1.7), self-contained so it works on every supported API level
 * (the platform only ships Ed25519 from Android 13). Verification only — the app never signs anything — and
 * only for a handful of bytes per update check, so plain [BigInteger] arithmetic is fast enough.
 */
object Ed25519 {
    private val P: BigInteger = BigInteger.ONE.shiftLeft(255) - BigInteger.valueOf(19)
    private val L: BigInteger = BigInteger.ONE.shiftLeft(252) + BigInteger("27742317777372353535851937790883648493")
    private val D: BigInteger = BigInteger.valueOf(-121665).mod(P) * BigInteger.valueOf(121666).modInverse(P) % P
    private val SQRT_M1: BigInteger = BigInteger.valueOf(2).modPow((P - BigInteger.ONE).shiftRight(2), P)
    private val TWO: BigInteger = BigInteger.valueOf(2)

    /** Extended coordinates (X, Y, Z, T) with x = X/Z, y = Y/Z, xy = T/Z. */
    private class Point(val x: BigInteger, val y: BigInteger, val z: BigInteger, val t: BigInteger)

    private val IDENTITY = Point(BigInteger.ZERO, BigInteger.ONE, BigInteger.ONE, BigInteger.ZERO)
    private val BASE: Point = run {
        val y = BigInteger.valueOf(4) * BigInteger.valueOf(5).modInverse(P) % P
        val x = recoverX(y, 0) ?: error("bad base point")
        Point(x, y, BigInteger.ONE, x * y % P)
    }

    fun verify(publicKey: ByteArray, message: ByteArray, signature: ByteArray): Boolean {
        if (publicKey.size != 32 || signature.size != 64) return false
        val a = decodePoint(publicKey) ?: return false
        val r = decodePoint(signature.copyOfRange(0, 32)) ?: return false
        val s = littleEndian(signature.copyOfRange(32, 64))
        if (s >= L) return false
        val digest = MessageDigest.getInstance("SHA-512").apply {
            update(signature, 0, 32)
            update(publicKey)
            update(message)
        }.digest()
        val h = littleEndian(digest) % L
        val sb = multiply(s, BASE)
        val rha = add(r, multiply(h, a))
        return equal(sb, rha)
    }

    private fun add(p: Point, q: Point): Point {
        val a = (p.y - p.x) * (q.y - q.x) % P
        val b = (p.y + p.x) * (q.y + q.x) % P
        val c = TWO * p.t * q.t * D % P
        val d = TWO * p.z * q.z % P
        val e = b - a
        val f = d - c
        val g = d + c
        val h = b + a
        return Point(e * f % P, g * h % P, f * g % P, e * h % P)
    }

    private fun multiply(scalar: BigInteger, point: Point): Point {
        var result = IDENTITY
        var addend = point
        var k = scalar
        while (k.signum() > 0) {
            if (k.testBit(0)) result = add(result, addend)
            addend = add(addend, addend)
            k = k.shiftRight(1)
        }
        return result
    }

    private fun equal(p: Point, q: Point): Boolean =
        (p.x * q.z - q.x * p.z).mod(P).signum() == 0 && (p.y * q.z - q.y * p.z).mod(P).signum() == 0

    private fun recoverX(y: BigInteger, sign: Int): BigInteger? {
        if (y >= P) return null
        val y2 = y * y % P
        val x2 = (y2 - BigInteger.ONE) * (D * y2 + BigInteger.ONE).modInverse(P) % P
        val x2m = x2.mod(P)
        if (x2m.signum() == 0) return if (sign == 1) null else BigInteger.ZERO
        var x = x2m.modPow((P + BigInteger.valueOf(3)).shiftRight(3), P)
        if ((x * x - x2m).mod(P).signum() != 0) x = x * SQRT_M1 % P
        if ((x * x - x2m).mod(P).signum() != 0) return null
        if (x.testBit(0) != (sign == 1)) x = P - x
        return x
    }

    private fun decodePoint(bytes: ByteArray): Point? {
        val sign = (bytes[31].toInt() ushr 7) and 1
        val copy = bytes.copyOf().also { it[31] = (it[31].toInt() and 0x7F).toByte() }
        val y = littleEndian(copy)
        val x = recoverX(y, sign) ?: return null
        return Point(x, y, BigInteger.ONE, x * y % P)
    }

    private fun littleEndian(bytes: ByteArray): BigInteger = BigInteger(1, bytes.reversedArray())
}
