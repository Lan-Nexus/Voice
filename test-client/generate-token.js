#!/usr/bin/env node

/**
 * JWT Token Generator for Voice Server Testing
 *
 * Usage: node generate-token.js [username] [roomId] [userId]
 */

const crypto = require('crypto');

// Configuration (must match voice server config)
const JWT_SECRET = process.env.JWT_SECRET || 'your-secret-key-change-me';

/**
 * Generate JWT token
 */
function generateToken(userId, roomId, username) {
  const header = {
    alg: 'HS256',
    typ: 'JWT',
  };

  const payload = {
    userId: userId,
    roomId: roomId,
    username: username,
    exp: Math.floor(Date.now() / 1000) + 3600, // 1 hour from now
  };

  // Base64URL encode
  const base64Header = base64UrlEncode(JSON.stringify(header));
  const base64Payload = base64UrlEncode(JSON.stringify(payload));

  // Create signature
  const signatureInput = `${base64Header}.${base64Payload}`;
  const signature = crypto
    .createHmac('sha256', JWT_SECRET)
    .update(signatureInput)
    .digest('base64')
    .replace(/\+/g, '-')
    .replace(/\//g, '_')
    .replace(/=/g, '');

  // Combine parts
  const token = `${base64Header}.${base64Payload}.${signature}`;

  return token;
}

/**
 * Base64URL encode
 */
function base64UrlEncode(str) {
  return Buffer.from(str)
    .toString('base64')
    .replace(/\+/g, '-')
    .replace(/\//g, '_')
    .replace(/=/g, '');
}

/**
 * Generate random ID
 */
function generateId() {
  return 'user-' + Math.random().toString(36).substr(2, 9);
}

// Parse command line arguments
const args = process.argv.slice(2);
const username = args[0] || 'TestUser';
const roomId = args[1] || 'test-room-1';
const userId = args[2] || generateId();

// Generate token
const token = generateToken(userId, roomId, username);

// Output
console.log('\n=== JWT Token Generated ===\n');
console.log('Username:', username);
console.log('User ID: ', userId);
console.log('Room ID: ', roomId);
console.log('\nToken:\n');
console.log(token);
console.log('\n\nCopy this token and paste it into the test client\'s JWT Token field.');
console.log('\nOr use it in a WebSocket URL:');
console.log(`ws://localhost:8080/signaling?token=${token}`);
console.log('\n');
