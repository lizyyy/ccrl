/*
 * Copyright 2013-2026, Corvusoft Ltd, All Rights Reserved.
 */

//System Includes
#include <cstdint>
#include <memory>

//Project Includes
#include <corvusoft/restbed/byte.hpp>
#include <corvusoft/restbed/web_socket_message.hpp>
#include <corvusoft/restbed/detail/web_socket_manager_impl.hpp>

//External Includes
#include <catch2/catch_all.hpp>
#include <catch2/catch_session.hpp>

//System Namespaces
using std::byte;
using std::uint64_t;

//Project Namespaces
using restbed::Bytes;
using restbed::WebSocketMessage;
using restbed::detail::WebSocketManagerImpl;

//External Namespaces

TEST_CASE( "web socket parse decodes the full 64-bit extended length", "[web_socket]" )
{
    // FIN + binary opcode, length marker 127 (8-byte extended length follows),
    // then an unmasked 64-bit big-endian length 0x0102030405060708.
    const Bytes frame
    {
        byte{ 0x82 }, byte{ 127 },
        byte{ 0x01 }, byte{ 0x02 }, byte{ 0x03 }, byte{ 0x04 },
        byte{ 0x05 }, byte{ 0x06 }, byte{ 0x07 }, byte{ 0x08 }
    };

    WebSocketManagerImpl manager;
    const auto message = manager.parse( frame );

    REQUIRE( message not_eq nullptr );

    // The buggy parser reads only 4 of the 8 length bytes and overwrites the
    // accumulator with the last read, yielding 0x04 instead of the real value.
    REQUIRE( message->get_extended_length( ) == static_cast< uint64_t >( 0x0102030405060708ULL ) );
}

TEST_CASE( "web socket parse decodes masked 64-bit extended length and payload", "[web_socket]" )
{
    // FIN + binary opcode, mask bit set, length marker 127 (8-byte extended
    // length follows), 8-byte big-endian length = 4, then a 4-byte mask key,
    // then 4 masked payload bytes.
    const uint8_t mask_key[ 4 ] = { 0xAA, 0xBB, 0xCC, 0xDD };
    const uint8_t plain[ 4 ]    = { 0x01, 0x02, 0x03, 0x04 };

    const Bytes frame
    {
        byte{ 0x82 }, byte{ 0xFF },                                             // FIN + binary, mask + len 127
        byte{ 0x00 }, byte{ 0x00 }, byte{ 0x00 }, byte{ 0x00 },
        byte{ 0x00 }, byte{ 0x00 }, byte{ 0x00 }, byte{ 0x04 },                 // 64-bit length = 4
        byte{ mask_key[ 0 ] }, byte{ mask_key[ 1 ] },
        byte{ mask_key[ 2 ] }, byte{ mask_key[ 3 ] },                           // mask key
        byte{ static_cast< uint8_t >( plain[ 0 ] ^ mask_key[ 0 ] ) },
        byte{ static_cast< uint8_t >( plain[ 1 ] ^ mask_key[ 1 ] ) },
        byte{ static_cast< uint8_t >( plain[ 2 ] ^ mask_key[ 2 ] ) },
        byte{ static_cast< uint8_t >( plain[ 3 ] ^ mask_key[ 3 ] ) }  // masked payload
    };

    WebSocketManagerImpl manager;
    const auto message = manager.parse( frame );

    REQUIRE( message not_eq nullptr );
    REQUIRE( message->get_extended_length( ) == static_cast< uint64_t >( 4 ) );
    REQUIRE( message->get_mask_flag( ) == true );

    // Verify mask key was decoded correctly (big-endian).
    const uint32_t expected_mask =
        ( static_cast< uint32_t >( mask_key[ 0 ] ) << 24 ) |
        ( static_cast< uint32_t >( mask_key[ 1 ] ) << 16 ) |
        ( static_cast< uint32_t >( mask_key[ 2 ] ) <<  8 ) |
          static_cast< uint32_t >( mask_key[ 3 ] );
    REQUIRE( message->get_mask( ) == expected_mask );

    // Verify payload was unmasked back to the original bytes.
    const auto data = message->get_data( );
    REQUIRE( data.size( ) == 4 );
    for ( size_t i = 0; i < 4; i++ )
    {
        REQUIRE( static_cast< uint8_t >( data[ i ] ) == plain[ i ] );
    }
}

TEST_CASE( "web socket parse decodes unmasked 64-bit extended length with realistic large value", "[web_socket]" )
{
    // A payload of 70000 bytes exceeds the 2-byte extended-length ceiling (65535)
    // and therefore requires the 8-byte form (length marker 127).  Verify the
    // parser decodes the full 64-bit value without truncation.
    const uint64_t large_length = 70000ULL;

    const Bytes frame
    {
        byte{ 0x82 }, byte{ 127 },
        byte{ ( large_length >> 56 ) & 0xFF }, byte{ ( large_length >> 48 ) & 0xFF },
        byte{ ( large_length >> 40 ) & 0xFF }, byte{ ( large_length >> 32 ) & 0xFF },
        byte{ ( large_length >> 24 ) & 0xFF }, byte{ ( large_length >> 16 ) & 0xFF },
        byte{ ( large_length >>  8 ) & 0xFF }, byte{   large_length         & 0xFF }
    };

    WebSocketManagerImpl manager;
    const auto message = manager.parse( frame );

    REQUIRE( message not_eq nullptr );
    REQUIRE( message->get_extended_length( ) == large_length );
    REQUIRE( message->get_length( ) == 127 );
}

TEST_CASE( "web socket parse rejects truncated 64-bit extended length header", "[web_socket]" )
{
    // Frame claims length marker 127 (needs 8 extended-length bytes) but only
    // provides 6.  The parser must reject this as truncated rather than reading
    // garbage or crashing.  This is exactly what the buggy parse_flags in
    // WebSocketImpl would feed to the parser (2 flag bytes + 4 length bytes).
    const Bytes frame
    {
        byte{ 0x82 }, byte{ 127 },
        byte{ 0x00 }, byte{ 0x00 }, byte{ 0x00 }, byte{ 0x00 },
        byte{ 0x01 }, byte{ 0x11 }   // only 6 of the required 8 length bytes
    };

    WebSocketManagerImpl manager;

    REQUIRE( manager.parse( frame ) == nullptr );
}

TEST_CASE( "web socket parse rejects a frame truncated before its mask", "[web_socket]" )
{
    // FIN + text opcode, mask bit set with a 0-length payload, but the 4 mask
    // bytes are missing. The length/mask bounds checks use unsigned arithmetic,
    // so the short-frame guard underflows and the parser reads past the end of
    // the packet. A truncated frame must be rejected with nullptr.
    const Bytes frame { byte{ 0x81 }, byte{ 0x80 }, byte{ 0x00 } };

    WebSocketManagerImpl manager;

    REQUIRE( manager.parse( frame ) == nullptr );
}

int main( int argc, char* argv[] )
{
    return Catch::Session().run( argc, argv );
}
