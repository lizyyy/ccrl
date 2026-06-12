/*
 * Copyright 2013-2026, Corvusoft Ltd, All Rights Reserved.
 */

//System Includes
#include <cstddef>
#include <cstdint>
#include <memory>
#include <functional>
#include <system_error>

//Project Includes
#include <corvusoft/restbed/byte.hpp>
#include <corvusoft/restbed/web_socket.hpp>
#include <corvusoft/restbed/web_socket_message.hpp>
#include <corvusoft/restbed/detail/socket_impl.hpp>
#include <corvusoft/restbed/detail/web_socket_impl.hpp>
#include <corvusoft/restbed/detail/web_socket_manager_impl.hpp>

//External Includes
#include <catch2/catch_all.hpp>
#include <catch2/catch_session.hpp>

//System Namespaces
using std::byte;
using std::size_t;
using std::function;
using std::uint32_t;
using std::uint64_t;
using std::error_code;
using std::make_shared;

//Project Namespaces
using restbed::Bytes;
using restbed::WebSocketMessage;
using restbed::detail::SocketImpl;
using restbed::detail::WebSocketImpl;
using restbed::detail::WebSocketManagerImpl;

//External Namespaces

namespace
{
    // A SocketImpl stand-in that records the byte count requested by the next
    // read instead of touching the network. This lets us assert how many frame
    // header bytes WebSocketImpl::parse_flags asks for after the opening two.
    struct RecordingSocket : public SocketImpl
    {
        explicit RecordingSocket( asio::io_context& context ) : SocketImpl( context ) { }

        void start_read( const size_t length,
                         const function< void ( const Bytes ) >,
                         const function< void ( const error_code ) > ) override
        {
            requested_length = length;
            read_requested = true;
        }

        size_t requested_length = 0;
        bool read_requested = false;
    };

    // Drives parse_flags with a two-byte opening header and returns the number
    // of bytes the implementation then tries to read for the rest of the header.
    size_t header_bytes_requested_for( const Bytes& header )
    {
        asio::io_context context;
        auto socket = make_shared< RecordingSocket >( context );

        WebSocketImpl web_socket;
        web_socket.m_manager = make_shared< WebSocketManagerImpl >( );
        web_socket.m_socket = socket;

        web_socket.parse_flags( header, nullptr );

        REQUIRE( socket->read_requested );
        return socket->requested_length;
    }
}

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

TEST_CASE( "web socket parse_flags reads eight length bytes for an unmasked 64-bit frame header", "[web_socket]" )
{
    // FIN + binary opcode, length marker 127 with the mask bit clear. RFC 6455
    // mandates an 8-byte (64-bit) extended length, so the follow-up read must
    // request exactly 8 bytes. The pre-fix parser requested only 4, leaving the
    // remaining 4 length bytes in the stream and misaligning everything after.
    const Bytes header { byte{ 0x82 }, byte{ 127 } };

    REQUIRE( header_bytes_requested_for( header ) == 8 );
}

TEST_CASE( "web socket parse_flags reads eight length bytes plus the mask for a masked 64-bit frame header", "[web_socket]" )
{
    // FIN + binary opcode, mask bit set, length marker 127: 8 extended-length
    // bytes followed by a 4-byte masking key, so the follow-up read must request
    // 12 bytes. The pre-fix parser requested only 8 (4 length + 4 mask).
    const Bytes header { byte{ 0x82 }, byte{ 0xFF } };

    REQUIRE( header_bytes_requested_for( header ) == 12 );
}

TEST_CASE( "web socket parse decodes a masked 64-bit frame header", "[web_socket]" )
{
    // FIN + binary, mask bit + length marker 127, an 8-byte big-endian extended
    // length of 0x0000000000010000 (65536, just past the 16-bit limit), a 4-byte
    // masking key 0xDEADBEEF, then the masked bytes for the payload "Hi". This
    // pins the masking-key offset to byte 10, i.e. after all 8 length bytes.
    const Bytes frame
    {
        byte{ 0x82 }, byte{ 0xFF },
        byte{ 0x00 }, byte{ 0x00 }, byte{ 0x00 }, byte{ 0x00 },
        byte{ 0x00 }, byte{ 0x01 }, byte{ 0x00 }, byte{ 0x00 },
        byte{ 0xDE }, byte{ 0xAD }, byte{ 0xBE }, byte{ 0xEF },
        byte{ 0x96 }, byte{ 0xC4 }
    };

    WebSocketManagerImpl manager;
    const auto message = manager.parse( frame );

    REQUIRE( message not_eq nullptr );
    REQUIRE( message->get_mask_flag( ) == true );
    REQUIRE( message->get_extended_length( ) == static_cast< uint64_t >( 0x0000000000010000ULL ) );
    REQUIRE( message->get_mask( ) == static_cast< uint32_t >( 0xDEADBEEFu ) );
    REQUIRE( message->get_data( ) == Bytes { byte{ 0x48 }, byte{ 0x69 } } );
}

int main( int argc, char* argv[] )
{
    return Catch::Session().run( argc, argv );
}
