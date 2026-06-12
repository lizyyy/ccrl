/*
 * Copyright 2013-2026, Corvusoft Ltd, All Rights Reserved.
 */

//System Includes
#include <cstdint>
#include <memory>
#include <string>

//Project Includes
#include <corvusoft/restbed/byte.hpp>
#include <corvusoft/restbed/web_socket_message.hpp>
#include <corvusoft/restbed/detail/web_socket_manager_impl.hpp>

//External Includes
#include <catch2/catch_all.hpp>
#include <catch2/catch_session.hpp>

//System Namespaces
using std::byte;
using std::string;
using std::uint8_t;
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

TEST_CASE( "web socket compose/parse roundtrip at payload boundary 125", "[web_socket]" )
{
    // 125 bytes: maximum single-byte length (no extended length field).
    const string payload( 125, 'A' );
    const auto original = std::make_shared< WebSocketMessage >(
        WebSocketMessage::OpCode::TEXT_FRAME, payload );

    WebSocketManagerImpl manager;
    const auto frame = manager.compose( original );
    const auto decoded = manager.parse( frame );

    REQUIRE( decoded not_eq nullptr );
    REQUIRE( decoded->get_length( ) == 125 );
    REQUIRE( decoded->get_extended_length( ) == 0 );
    REQUIRE( decoded->get_data( ).size( ) == 125 );
}

TEST_CASE( "web socket compose/parse roundtrip at payload boundary 126", "[web_socket]" )
{
    // 126 bytes: minimum payload that requires 16-bit extended length (marker 126).
    const string payload( 126, 'B' );
    const auto original = std::make_shared< WebSocketMessage >(
        WebSocketMessage::OpCode::TEXT_FRAME, payload );

    WebSocketManagerImpl manager;
    const auto frame = manager.compose( original );
    const auto decoded = manager.parse( frame );

    REQUIRE( decoded not_eq nullptr );
    REQUIRE( decoded->get_length( ) == 126 );
    REQUIRE( decoded->get_extended_length( ) == 126 );
    REQUIRE( decoded->get_data( ).size( ) == 126 );

    // Verify the second byte in the frame is the 16-bit marker (0x7E = 126).
    REQUIRE( static_cast<uint8_t>( frame[ 1 ] & std::byte{ 0x7F } ) == 126 );
}

TEST_CASE( "web socket compose/parse roundtrip at payload boundary 65535", "[web_socket]" )
{
    // 65535 bytes: maximum 16-bit extended length (0xFFFF). Must use marker 126,
    // NOT marker 127 (which would waste 6 extra bytes in the header).
    const string payload( 65535, 'C' );
    const auto original = std::make_shared< WebSocketMessage >(
        WebSocketMessage::OpCode::TEXT_FRAME, payload );

    REQUIRE( original->get_length( ) == 126 );
    REQUIRE( original->get_extended_length( ) == 65535 );

    WebSocketManagerImpl manager;
    const auto frame = manager.compose( original );
    const auto decoded = manager.parse( frame );

    REQUIRE( decoded not_eq nullptr );
    REQUIRE( decoded->get_length( ) == 126 );
    REQUIRE( decoded->get_extended_length( ) == 65535 );
    REQUIRE( decoded->get_data( ).size( ) == 65535 );

    // Frame header: [FIN+opcode, 0x7E, hi, lo] = 4 bytes for unmasked 16-bit length.
    REQUIRE( static_cast<uint8_t>( frame[ 1 ] & std::byte{ 0x7F } ) == 126 );
    REQUIRE( frame.size( ) == 4 + 65535 );
}

TEST_CASE( "web socket compose/parse roundtrip at payload boundary 65536", "[web_socket]" )
{
    // 65536 bytes: one past the 16-bit maximum. Must use marker 127 (64-bit extended).
    const string payload( 65536, 'D' );
    const auto original = std::make_shared< WebSocketMessage >(
        WebSocketMessage::OpCode::TEXT_FRAME, payload );

    REQUIRE( original->get_length( ) == 127 );
    REQUIRE( original->get_extended_length( ) == 65536 );

    WebSocketManagerImpl manager;
    const auto frame = manager.compose( original );
    const auto decoded = manager.parse( frame );

    REQUIRE( decoded not_eq nullptr );
    REQUIRE( decoded->get_length( ) == 127 );
    REQUIRE( decoded->get_extended_length( ) == 65536 );
    REQUIRE( decoded->get_data( ).size( ) == 65536 );

    // Frame header: [FIN+opcode, 0x7F, 8 length bytes] = 10 bytes for unmasked 64-bit length.
    REQUIRE( static_cast<uint8_t>( frame[ 1 ] & std::byte{ 0x7F } ) == 127 );
    REQUIRE( frame.size( ) == 10 + 65536 );
}

int main( int argc, char* argv[] )
{
    return Catch::Session().run( argc, argv );
}
